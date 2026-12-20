package handlers

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/IbrahimBulle/schoolmanagement/internal/database"
	"github.com/google/uuid"
)

type mpesaConfig struct {
	baseURL, shortcode, passkey, consumerKey, consumerSecret, callbackURL, callbackToken, transactionType string
}

type stkPushRequest struct {
	BusinessShortCode string `json:"BusinessShortCode"`
	Password          string `json:"Password"`
	Timestamp         string `json:"Timestamp"`
	TransactionType   string `json:"TransactionType"`
	Amount            int64  `json:"Amount"`
	PartyA            string `json:"PartyA"`
	PartyB            string `json:"PartyB"`
	PhoneNumber       string `json:"PhoneNumber"`
	CallBackURL       string `json:"CallBackURL"`
	AccountReference  string `json:"AccountReference"`
	TransactionDesc   string `json:"TransactionDesc"`
}

type stkPushResponse struct {
	MerchantRequestID   string `json:"MerchantRequestID"`
	CheckoutRequestID   string `json:"CheckoutRequestID"`
	ResponseCode        string `json:"ResponseCode"`
	ResponseDescription string `json:"ResponseDescription"`
	CustomerMessage     string `json:"CustomerMessage"`
}

type stkCallback struct {
	Body struct {
		STKCallback struct {
			MerchantRequestID string `json:"MerchantRequestID"`
			CheckoutRequestID string `json:"CheckoutRequestID"`
			ResultCode        int    `json:"ResultCode"`
			ResultDesc        string `json:"ResultDesc"`
			Metadata          struct {
				Items []struct {
					Name  string `json:"Name"`
					Value any    `json:"Value"`
				} `json:"Item"`
			} `json:"CallbackMetadata"`
		} `json:"stkCallback"`
	} `json:"Body"`
}

func loadMPesaConfig() (mpesaConfig, error) {
	cfg := mpesaConfig{
		baseURL:         strings.TrimRight(strings.TrimSpace(os.Getenv("MPESA_BASE_URL")), "/"),
		shortcode:       strings.TrimSpace(os.Getenv("MPESA_SHORTCODE")),
		passkey:         strings.TrimSpace(os.Getenv("MPESA_PASSKEY")),
		consumerKey:     strings.TrimSpace(os.Getenv("MPESA_CONSUMER_KEY")),
		consumerSecret:  strings.TrimSpace(os.Getenv("MPESA_CONSUMER_SECRET")),
		callbackURL:     strings.TrimSpace(os.Getenv("MPESA_CALLBACK_URL")),
		callbackToken:   strings.TrimSpace(os.Getenv("MPESA_CALLBACK_TOKEN")),
		transactionType: strings.TrimSpace(os.Getenv("MPESA_TRANSACTION_TYPE")),
	}
	if cfg.baseURL == "" {
		cfg.baseURL = "https://sandbox.safaricom.co.ke"
	}
	if cfg.transactionType == "" {
		cfg.transactionType = "CustomerPayBillOnline"
	}
	if cfg.shortcode == "" || cfg.passkey == "" || cfg.consumerKey == "" || cfg.consumerSecret == "" || cfg.callbackURL == "" || cfg.callbackToken == "" {
		return cfg, errors.New("configure MPESA_SHORTCODE, MPESA_PASSKEY, MPESA_CONSUMER_KEY, MPESA_CONSUMER_SECRET, MPESA_CALLBACK_URL and MPESA_CALLBACK_TOKEN")
	}
	callback, err := url.Parse(cfg.callbackURL)
	if err != nil || callback.Scheme != "https" || callback.Host == "" {
		return cfg, errors.New("MPESA_CALLBACK_URL must be a public HTTPS URL reachable by Safaricom")
	}
	query := callback.Query()
	query.Set("token", cfg.callbackToken)
	callback.RawQuery = query.Encode()
	cfg.callbackURL = callback.String()
	return cfg, nil
}

func normalizeKenyanPhone(phone string) (string, error) {
	phone = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(phone))
	phone = strings.TrimPrefix(phone, "+")
	switch {
	case len(phone) == 10 && phone[0] == '0':
		phone = "254" + phone[1:]
	case len(phone) == 9 && (phone[0] == '7' || phone[0] == '1'):
		phone = "254" + phone
	}
	if len(phone) != 12 || !strings.HasPrefix(phone, "254") || (phone[3] != '7' && phone[3] != '1') {
		return "", errors.New("enter a Kenyan mobile number such as 0712345678 or 254712345678")
	}
	for _, r := range phone {
		if r < '0' || r > '9' {
			return "", errors.New("phone number must contain digits only")
		}
	}
	return phone, nil
}

func parseWholeShillings(value string) (int64, error) {
	amount, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 1 || math.Trunc(amount) != amount || amount > math.MaxInt32 {
		return 0, errors.New("M-Pesa amount must be a whole number of KES, at least 1")
	}
	return int64(amount), nil
}

func (h *Apiconfig) mpesaAccessToken(ctx context.Context, cfg mpesaConfig) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.baseURL+"/oauth/v1/generate?grant_type=client_credentials", nil)
	if err != nil {
		return "", err
	}
	credentials := base64.StdEncoding.EncodeToString([]byte(cfg.consumerKey + ":" + cfg.consumerSecret))
	req.Header.Set("Authorization", "Basic "+credentials)
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", fmt.Errorf("could not reach Daraja OAuth: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Daraja OAuth returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var result struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &result); err != nil || result.AccessToken == "" {
		return "", errors.New("Daraja OAuth response did not include an access token")
	}
	return result.AccessToken, nil
}

func (h *Apiconfig) sendSTKPush(ctx context.Context, cfg mpesaConfig, token, phone string, amount int64, invoiceID uuid.UUID) (stkPushResponse, error) {
	timestamp := time.Now().In(time.FixedZone("EAT", 3*60*60)).Format("20060102150405")
	password := base64.StdEncoding.EncodeToString([]byte(cfg.shortcode + cfg.passkey + timestamp))
	reference := "SCH" + strings.ToUpper(strings.ReplaceAll(invoiceID.String(), "-", ""))[:8]
	payload := stkPushRequest{
		BusinessShortCode: cfg.shortcode,
		Password:          password,
		Timestamp:         timestamp,
		TransactionType:   cfg.transactionType,
		Amount:            amount,
		PartyA:            phone,
		PartyB:            cfg.shortcode,
		PhoneNumber:       phone,
		CallBackURL:       cfg.callbackURL,
		AccountReference:  reference,
		TransactionDesc:   "School fees payment",
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return stkPushResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.baseURL+"/mpesa/stkpush/v1/processrequest", bytes.NewReader(encoded))
	if err != nil {
		return stkPushResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return stkPushResponse{}, fmt.Errorf("could not reach Daraja STK Push: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return stkPushResponse{}, err
	}
	var result stkPushResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return stkPushResponse{}, fmt.Errorf("could not read Daraja STK response (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || result.ResponseCode != "0" || result.CheckoutRequestID == "" || result.MerchantRequestID == "" {
		detail := result.ResponseDescription
		if detail == "" {
			detail = strings.TrimSpace(string(body))
		}
		return stkPushResponse{}, fmt.Errorf("Daraja rejected STK Push (HTTP %d): %s", resp.StatusCode, detail)
	}
	return result, nil
}

func (h *Apiconfig) startMPesaPayment(ctx context.Context, schoolID, accountID uuid.UUID, amountText, phoneText string) (map[string]any, int, error) {
	cfg, err := loadMPesaConfig()
	if err != nil {
		return nil, http.StatusServiceUnavailable, err
	}
	amount, err := parseWholeShillings(amountText)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	phone, err := normalizeKenyanPhone(phoneText)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	var balanceText string
	err = h.DBConn.QueryRowContext(ctx, `SELECT (sfa.amount_due-COALESCE(SUM(p.amount) FILTER (WHERE p.status='completed'),0))::text FROM student_fee_accounts sfa LEFT JOIN payments p ON p.student_fee_account_id=sfa.id WHERE sfa.id=$1 AND sfa.school_id=$2 GROUP BY sfa.id`, accountID, schoolID).Scan(&balanceText)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, http.StatusNotFound, errors.New("fee account not found")
	}
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not check invoice balance")
	}
	balance, err := strconv.ParseFloat(balanceText, 64)
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not read invoice balance")
	}
	if float64(amount) > balance {
		return nil, http.StatusBadRequest, fmt.Errorf("payment exceeds the outstanding balance of KES %.2f", balance)
	}
	var duplicatePending bool
	if err := h.DBConn.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM payments
			WHERE student_fee_account_id=$1 AND school_id=$2 AND status='pending' AND method='mpesa'
			  AND amount=$3 AND created_at > NOW() - INTERVAL '2 minutes'
		)`, accountID, schoolID, strconv.FormatInt(amount, 10)).Scan(&duplicatePending); err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not check pending payments")
	}
	if duplicatePending {
		return nil, http.StatusConflict, errors.New("an M-Pesa request for this amount is already in progress; approve it on your phone or wait two minutes")
	}
	payment, err := h.DB.CreatePayment(ctx, database.CreatePaymentParams{
		StudentFeeAccountID: accountID,
		Amount:              strconv.FormatInt(amount, 10),
		Method:              "mpesa",
		PhoneNumber:         sql.NullString{String: phone, Valid: true},
		SchoolID:            schoolID,
	})
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not create pending payment")
	}
	failPayment := func(reason error) (map[string]any, int, error) {
		_, _ = h.DBConn.ExecContext(ctx, `UPDATE payments SET status='failed' WHERE id=$1`, payment.ID)
		return nil, http.StatusBadGateway, reason
	}
	token, err := h.mpesaAccessToken(ctx, cfg)
	if err != nil {
		return failPayment(err)
	}
	result, err := h.sendSTKPush(ctx, cfg, token, phone, amount, accountID)
	if err != nil {
		return failPayment(err)
	}
	_, err = h.DBConn.ExecContext(ctx, `INSERT INTO mpesa_payment_attempts(payment_id,checkout_request_id,merchant_request_id) VALUES($1,$2,$3)`, payment.ID, result.CheckoutRequestID, result.MerchantRequestID)
	if err != nil {
		log.Printf("store M-Pesa checkout IDs for payment %s: %v", payment.ID, err)
		return failPayment(errors.New("STK prompt was sent but payment tracking failed; contact the school office"))
	}
	message := result.CustomerMessage
	if message == "" {
		message = "M-Pesa prompt sent. Complete it on your phone to finish payment."
	}
	return map[string]any{
		"success":           true,
		"paymentId":         payment.ID,
		"status":            "pending",
		"message":           message,
		"customerMessage":   message,
		"checkoutRequestId": result.CheckoutRequestID,
		"merchantRequestId": result.MerchantRequestID,
	}, http.StatusAccepted, nil
}

func (h *Apiconfig) MPesaCallback(w http.ResponseWriter, r *http.Request) {
	cfg, err := loadMPesaConfig()
	if err != nil {
		log.Printf("M-Pesa callback configuration: %v", err)
		http.Error(w, "callback unavailable", http.StatusServiceUnavailable)
		return
	}
	providedToken := r.URL.Query().Get("token")
	if subtle.ConstantTimeCompare([]byte(providedToken), []byte(cfg.callbackToken)) != 1 {
		http.Error(w, "unauthorized callback", http.StatusUnauthorized)
		return
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.UseNumber()
	var callback stkCallback
	if err := decoder.Decode(&callback); err != nil {
		http.Error(w, "invalid callback", http.StatusBadRequest)
		return
	}
	stk := callback.Body.STKCallback
	if stk.CheckoutRequestID == "" || stk.MerchantRequestID == "" {
		http.Error(w, "missing checkout identifiers", http.StatusBadRequest)
		return
	}
	tx, err := h.DBConn.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "callback processing failed", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	var paymentID uuid.UUID
	var merchantRequestID, amountText, status string
	err = tx.QueryRowContext(r.Context(), `SELECT a.payment_id,a.merchant_request_id,p.amount::text,p.status FROM mpesa_payment_attempts a JOIN payments p ON p.id=a.payment_id WHERE a.checkout_request_id=$1 FOR UPDATE OF a,p`, stk.CheckoutRequestID).Scan(&paymentID, &merchantRequestID, &amountText, &status)
	if errors.Is(err, sql.ErrNoRows) {
		log.Printf("M-Pesa callback for unknown checkout request %s", stk.CheckoutRequestID)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Acknowledged"}`))
		return
	}
	if err != nil {
		log.Printf("look up M-Pesa callback: %v", err)
		http.Error(w, "callback processing failed", http.StatusInternalServerError)
		return
	}
	if merchantRequestID != stk.MerchantRequestID {
		log.Printf("M-Pesa merchant request ID mismatch for payment %s", paymentID)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Acknowledged"}`))
		return
	}
	if status == "completed" || status == "cancelled" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Already processed"}`))
		return
	}
	metadata := make(map[string]any)
	for _, item := range stk.Metadata.Items {
		metadata[item.Name] = item.Value
	}
	resultDescription := stk.ResultDesc
	var callbackAmount float64
	var receipt, phone string
	if stk.ResultCode == 0 {
		callbackAmount, err = callbackNumber(metadata["Amount"])
		if err != nil {
			resultDescription = "M-Pesa callback did not include a valid amount"
		} else {
			receipt = callbackText(metadata["MpesaReceiptNumber"])
			phone, _ = normalizeKenyanPhone(callbackText(metadata["PhoneNumber"]))
			requestedAmount, parseErr := strconv.ParseFloat(amountText, 64)
			if parseErr != nil || math.Abs(callbackAmount-requestedAmount) > 0.001 {
				resultDescription = "M-Pesa callback amount did not match the invoice payment"
			} else if receipt == "" {
				resultDescription = "M-Pesa callback did not include a receipt number"
			}
		}
	}
	if stk.ResultCode == 0 && receipt != "" && resultDescription == stk.ResultDesc {
		_, err = tx.ExecContext(r.Context(), `UPDATE payments SET status='completed',transaction_reference=$2,phone_number=COALESCE(NULLIF($3,''),phone_number),completed_at=NOW() WHERE id=$1`, paymentID, receipt, phone)
	} else {
		if stk.ResultCode == 0 && resultDescription == stk.ResultDesc {
			resultDescription = "M-Pesa payment could not be verified"
		}
		_, err = tx.ExecContext(r.Context(), `UPDATE payments SET status='failed' WHERE id=$1`, paymentID)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE mpesa_payment_attempts SET result_code=$2,result_description=$3,receipt_number=NULLIF($4,''),callback_received_at=NOW() WHERE payment_id=$1`, paymentID, stk.ResultCode, resultDescription, receipt)
	}
	if err != nil {
		log.Printf("update M-Pesa callback for payment %s: %v", paymentID, err)
		http.Error(w, "callback processing failed", http.StatusInternalServerError)
		return
	}
	if err = tx.Commit(); err != nil {
		log.Printf("commit M-Pesa callback for payment %s: %v", paymentID, err)
		http.Error(w, "callback processing failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ResultCode":0,"ResultDesc":"Received successfully"}`))
}

func callbackText(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	default:
		return ""
	}
}
func callbackNumber(value any) (float64, error) { return strconv.ParseFloat(callbackText(value), 64) }
