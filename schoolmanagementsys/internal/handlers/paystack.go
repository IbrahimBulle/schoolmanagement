package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type paystackInitializeResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AuthorizationURL string `json:"authorization_url"`
		AccessCode       string `json:"access_code"`
		Reference        string `json:"reference"`
	} `json:"data"`
}

type paystackTransaction struct {
	Status    string `json:"status"`
	Reference string `json:"reference"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Channel   string `json:"channel"`
	PaidAt    string `json:"paid_at"`
}

type paystackVerifyResponse struct {
	Status  bool                `json:"status"`
	Message string              `json:"message"`
	Data    paystackTransaction `json:"data"`
}

func paystackBaseURL() string {
	return strings.TrimRight(envValue("PAYSTACK_BASE_URL", "https://api.paystack.co"), "/")
}

// loadPlatformPaystackConfig returns the superadmin's Paystack keys.
func (h *Apiconfig) loadPlatformPaystackConfig(ctx context.Context) (string, string, error) {
	var publicKey, secretKey string
	err := h.DBConn.QueryRowContext(ctx, `SELECT paystack_public_key, paystack_secret_key FROM platform_settings WHERE id=TRUE`).Scan(&publicKey, &secretKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	publicKey = strings.TrimSpace(publicKey)
	secretKey = strings.TrimSpace(secretKey)
	if publicKey == "" {
		publicKey = strings.TrimSpace(os.Getenv("PAYSTACK_PUBLIC_KEY"))
	}
	if secretKey == "" {
		secretKey = strings.TrimSpace(os.Getenv("PAYSTACK_SECRET_KEY"))
	}
	return publicKey, secretKey, nil
}

func parsePaystackAmount(value string) (float64, int64, error) {
	amount, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 1 || amount > 100000000 {
		return 0, 0, errors.New("Paystack amount must be at least KES 1")
	}
	cents := int64(math.Round(amount * 100))
	if cents < 100 || math.Abs(float64(cents)/100-amount) > 0.001 {
		return 0, 0, errors.New("Paystack amount can have at most 2 decimal places")
	}
	return amount, cents, nil
}

func paystackInitialize(ctx context.Context, secretKey, reference, email string, cents int64, callbackURL string, metadata map[string]any) (string, error) {
	payload := map[string]any{
		"email":        email,
		"amount":       cents,
		"currency":     "KES",
		"reference":    reference,
		"callback_url": callbackURL,
		"metadata":     metadata,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, paystackBaseURL()+"/transaction/initialize", bytes.NewReader(encoded))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+secretKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 25 * time.Second}).Do(req)
	if err != nil {
		return "", fmt.Errorf("could not reach Paystack: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var result paystackInitializeResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("could not read Paystack response (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !result.Status || result.Data.AuthorizationURL == "" {
		detail := result.Message
		if detail == "" {
			detail = strings.TrimSpace(string(body))
			if len(detail) > 300 {
				detail = detail[:300]
			}
		}
		return "", fmt.Errorf("Paystack rejected the payment request (HTTP %d): %s", resp.StatusCode, detail)
	}
	return result.Data.AuthorizationURL, nil
}

func paystackVerify(ctx context.Context, secretKey, reference string) (paystackTransaction, error) {
	endpoint := paystackBaseURL() + "/transaction/verify/" + url.PathEscape(reference)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return paystackTransaction{}, err
	}
	req.Header.Set("Authorization", "Bearer "+secretKey)
	resp, err := (&http.Client{Timeout: 25 * time.Second}).Do(req)
	if err != nil {
		return paystackTransaction{}, fmt.Errorf("could not reach Paystack: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return paystackTransaction{}, err
	}
	var result paystackVerifyResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return paystackTransaction{}, fmt.Errorf("could not read Paystack verification response (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !result.Status {
		detail := result.Message
		if detail == "" {
			detail = strings.TrimSpace(string(body))
			if len(detail) > 300 {
				detail = detail[:300]
			}
		}
		return paystackTransaction{}, fmt.Errorf("Paystack verification failed (HTTP %d): %s", resp.StatusCode, detail)
	}
	return result.Data, nil
}

// startPlatformPaystackPayment creates a pending platform payment and returns
// the Paystack checkout URL. It uses the superadmin's Paystack secret key.
func (h *Apiconfig) startPlatformPaystackPayment(ctx context.Context, schoolID, invoiceID uuid.UUID, amountText, email, callbackURL string) (map[string]any, int, error) {
	_, secretKey, err := h.loadPlatformPaystackConfig(ctx)
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not load Paystack settings")
	}
	if secretKey == "" {
		return nil, http.StatusServiceUnavailable, errors.New("Paystack is not set up. The platform administrator must add the secret key.")
	}
	var invoiceAmountText, invoiceStatus, paidText string
	err = h.DBConn.QueryRowContext(ctx, `
		SELECT i.amount::text, i.status,
		       COALESCE((SELECT SUM(pp.amount) FROM platform_payments pp WHERE pp.invoice_id=i.id AND pp.status='completed'),0)::text
		FROM platform_invoices i WHERE i.id=$1 AND i.school_id=$2`, invoiceID, schoolID).
		Scan(&invoiceAmountText, &invoiceStatus, &paidText)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, http.StatusNotFound, errors.New("platform invoice not found")
	}
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not check invoice balance")
	}
	if invoiceStatus != "pending" {
		return nil, http.StatusBadRequest, errors.New("this invoice is not pending payment")
	}
	invoiceAmount, _ := strconv.ParseFloat(invoiceAmountText, 64)
	paid, _ := strconv.ParseFloat(paidText, 64)
	balance := invoiceAmount - paid
	if balance < 1 {
		return nil, http.StatusBadRequest, errors.New("this invoice has no outstanding balance")
	}
	if strings.TrimSpace(amountText) == "" {
		amountText = strconv.FormatFloat(balance, 'f', 2, 64)
	}
	amount, cents, err := parsePaystackAmount(amountText)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	if amount > balance+0.001 {
		return nil, http.StatusBadRequest, fmt.Errorf("payment exceeds the outstanding balance of KES %.2f", balance)
	}
	reference := "PS" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))[:16]
	var paymentID uuid.UUID
	err = h.DBConn.QueryRowContext(ctx, `
		INSERT INTO platform_payments(school_id, invoice_id, amount, method, reference, status, notes)
		VALUES($1,$2,$3,'paystack',$4,'pending','') RETURNING id`,
		schoolID, invoiceID, strconv.FormatFloat(amount, 'f', 2, 64), reference).Scan(&paymentID)
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not create pending payment")
	}
	authorizationURL, err := paystackInitialize(ctx, secretKey, reference, email, cents, callbackURL, map[string]any{
		"invoiceId": invoiceID.String(),
		"schoolId":  schoolID.String(),
	})
	if err != nil {
		_, _ = h.DBConn.ExecContext(ctx, `UPDATE platform_payments SET status='failed' WHERE id=$1`, paymentID)
		return nil, http.StatusBadGateway, err
	}
	return map[string]any{
		"success":          true,
		"paymentId":        paymentID,
		"reference":        reference,
		"authorizationUrl": authorizationURL,
		"status":           "pending",
		"message":          "Redirecting to Paystack checkout. Complete the payment, then you will return here.",
	}, http.StatusOK, nil
}

// verifyPlatformPaystackPayment confirms a Paystack payment after the payer
// returns to the platform billing page.
func (h *Apiconfig) verifyPlatformPaystackPayment(ctx context.Context, schoolID uuid.UUID, reference string) (map[string]any, int, error) {
	_, secretKey, err := h.loadPlatformPaystackConfig(ctx)
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not load Paystack settings")
	}
	if secretKey == "" {
		return nil, http.StatusServiceUnavailable, errors.New("Paystack is not set up. The platform administrator must add the secret key.")
	}
	var paymentID uuid.UUID
	var amountText, status string
	err = h.DBConn.QueryRowContext(ctx, `
		SELECT id, amount::text, status FROM platform_payments
		WHERE reference=$1 AND school_id=$2 AND method='paystack'`, reference, schoolID).
		Scan(&paymentID, &amountText, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, http.StatusNotFound, errors.New("Paystack payment not found")
	}
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not check the Paystack payment")
	}
	if status == "completed" {
		return map[string]any{
			"success": true, "status": "completed", "paymentId": paymentID,
			"message": "Payment already confirmed. Thank you.",
		}, http.StatusOK, nil
	}
	transaction, err := paystackVerify(ctx, secretKey, reference)
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	fail := func(message string) (map[string]any, int, error) {
		_, _ = h.DBConn.ExecContext(ctx, `UPDATE platform_payments SET status='failed' WHERE id=$1 AND status <> 'completed'`, paymentID)
		return nil, http.StatusBadRequest, errors.New(message)
	}
	if transaction.Status != "success" {
		return fail(fmt.Sprintf("Paystack payment was not successful (status: %s)", transaction.Status))
	}
	expected, _ := strconv.ParseFloat(amountText, 64)
	if transaction.Amount != int64(math.Round(expected*100)) {
		return fail("Paystack amount does not match the invoice payment")
	}
	if transaction.Currency != "" && !strings.EqualFold(transaction.Currency, "KES") {
		return fail("Paystack payment currency must be KES")
	}
	tx, err := h.DBConn.BeginTx(ctx, nil)
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not confirm the Paystack payment")
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE platform_payments SET status='completed', paid_at=NOW() WHERE id=$1`, paymentID); err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not confirm the Paystack payment")
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE platform_invoices SET status='paid', updated_at=NOW()
		WHERE id=(SELECT invoice_id FROM platform_payments WHERE id=$1)
		  AND status='pending'
		  AND amount <= (SELECT COALESCE(SUM(amount),0) FROM platform_payments WHERE invoice_id=platform_invoices.id AND status='completed')`, paymentID); err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not update the invoice")
	}
	if err := tx.Commit(); err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not confirm the Paystack payment")
	}
	return map[string]any{
		"success": true, "status": "completed", "paymentId": paymentID,
		"message": "Payment confirmed. Thank you.",
	}, http.StatusOK, nil
}
