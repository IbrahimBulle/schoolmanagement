import { useEffect, useMemo, useState } from "react";
import { FiBookOpen, FiShield, FiStar, FiX } from "react-icons/fi";
import { apiGet, apiPost, apiPut } from "./api";
import { printBrandedReport } from "./brandedReport";
import { formatKenyaDate } from "./time";
import { FeeSkeleton } from "./Skeleton";

const get = (row, ...keys) => {
  for (const key of keys) {
    let value = row?.[key];
    if (value && typeof value === "object" && "Valid" in value)
      value = value.Valid
        ? (value.String ?? value.Int64 ?? value.Float64 ?? "")
        : "";
    if (value !== undefined && value !== null) return value;
  }
  return "";
};
const missingRowKeys = new WeakMap();
let missingRowKeyCounter = 0;
const rowKey = (row) => {
  const value = get(row, "id", "ID");
  if (value !== "") return String(value);
  if (!row || typeof row !== "object") return `missing-${String(row)}`;
  if (!missingRowKeys.has(row))
    missingRowKeys.set(row, `missing-row-${++missingRowKeyCounter}`);
  return missingRowKeys.get(row);
};
const money = (value) =>
  `KES ${Number(value || 0).toLocaleString("en-KE", { maximumFractionDigits: 2 })}`;
const message = (error) =>
  error?.message || "Could not load your school information.";

function Metric({ label, value, detail }) {
  return (
    <div className="stat-card">
      <span>{label}</span>
      <strong>{value}</strong>
      <small>{detail}</small>
    </div>
  );
}

function StudentSwitcher({ students, selectedId, onSelect }) {
  if (!students || students.length < 2) return null;
  return (
    <div className="child-tabs" role="tablist" aria-label="Choose a student">
      {students.map((student) => (
        <button
          key={get(student, "id")}
          type="button"
          role="tab"
          aria-selected={String(get(student, "id")) === String(selectedId)}
          className={`child-tab ${String(get(student, "id")) === String(selectedId) ? "selected" : ""}`}
          onClick={() => onSelect(String(get(student, "id")))}
        >
          <strong>{get(student, "name")}</strong>
          <small>
            {get(student, "relationship") === "self" ? "Student" : "Child"}
            {get(student, "className") ? ` · ${get(student, "className")}` : ""}
          </small>
        </button>
      ))}
    </div>
  );
}

function usePortalStudents() {
  const [students, setStudents] = useState([]);
  const [selectedId, setSelectedId] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  useEffect(() => {
    let alive = true;
    apiGet("/portal/students")
      .then((data) => {
        if (!alive) return;
        const list = Array.isArray(data) ? data : [];
        setStudents(list);
        if (list.length) setSelectedId(String(get(list[0], "id")));
        setError("");
      })
      .catch((err) => alive && setError(message(err)))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, []);
  const selected = students.find(
    (student) => String(get(student, "id")) === String(selectedId),
  );
  return { students, selected, selectedId, setSelectedId, loading, error };
}

export function StudentDashboard({ onOpen }) {
  const portal = usePortalStudents();
  const [profile, setProfile] = useState(null);
  const [units, setUnits] = useState([]);
  const [results, setResults] = useState([]);
  const [fees, setFees] = useState([]);
  const [term, setTerm] = useState(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!portal.selectedId) return;
    let alive = true;
    setLoading(true);
    setError("");
    (async () => {
      try {
        const [profileRes, unitsRes, termsRes, feesRes] = await Promise.all([
          apiGet(`/portal/students/${portal.selectedId}`),
          apiGet(`/portal/students/${portal.selectedId}/units`),
          apiGet("/portal/terms"),
          apiGet(`/portal/students/${portal.selectedId}/fees`),
        ]);
        if (!alive) return;
        setProfile(profileRes);
        setUnits(Array.isArray(unitsRes) ? unitsRes : []);
        setFees(Array.isArray(feesRes) ? feesRes : []);
        const terms = Array.isArray(termsRes) ? termsRes : [];
        const active = terms.find((item) => String(get(item, "status", "Status")).toLowerCase() === "active") || terms[0] || null;
        setTerm(active);
        if (active) {
          try {
            const res = await apiGet(`/portal/students/${portal.selectedId}/results?termid=${encodeURIComponent(get(active, "id", "ID"))}&year=${encodeURIComponent(get(active, "year", "Year"))}`);
            if (alive) setResults(Array.isArray(res) ? res : []);
          } catch {
            if (alive) setResults([]);
          }
        } else {
          setResults([]);
        }
      } catch (err) {
        if (alive) setError(message(err));
      } finally {
        if (alive) setLoading(false);
      }
    })();
    return () => {
      alive = false;
    };
  }, [portal.selectedId]);

  const name = get(profile, "name") || "Student";
  const totalDue = fees.reduce((sum, item) => sum + Number(get(item, "amountDue", "AmountDue", "amount", "Amount") || 0), 0);
  const totalPaid = fees.reduce((sum, item) => sum + Number(get(item, "amountPaid", "AmountPaid", "amount_paid") || 0), 0);
  const balance = fees.reduce((sum, item) => sum + Number(get(item, "balance", "Balance") || 0), 0);
  const average = results.length
    ? (results.reduce((sum, row) => sum + Number(get(row, "score", "Score") || 0), 0) / results.length).toFixed(1)
    : "-";

  if (portal.loading) return <div className="admin-loading">Loading your school dashboard...</div>;
  if (portal.error) return <div className="admin-notice error">{portal.error}</div>;
  if (!portal.students.length) {
    return (
      <>
        <header className="page-heading">
          <div>
            <span className="eyebrow">STUDENT &amp; PARENT PORTAL</span>
            <h1>Welcome</h1>
            <p>No student records are linked to your account yet. Ask your school administrator to link you.</p>
          </div>
        </header>
      </>
    );
  }

  return (
    <>
      <header className="page-heading">
        <div>
          <span className="eyebrow">STUDENT &amp; PARENT PORTAL</span>
          <h1>Hi, {name}</h1>
          <p>
            {get(term, "name", "Name") || "Your school"} {get(term, "year", "Year")} - learning and fee account.
          </p>
        </div>
        <div className="heading-actions">
          <button className="button secondary" onClick={() => onOpen("My profile")}>My profile</button>
        </div>
      </header>
      <StudentSwitcher students={portal.students} selectedId={portal.selectedId} onSelect={portal.setSelectedId} />
      {(error || portal.error) && <div className="admin-notice error">{error || portal.error}</div>}
      {loading ? (
        <div className="admin-loading">Loading {name}'s dashboard...</div>
      ) : (
        <>
          <div className="stat-grid">
            <Metric label="Term average" value={average === "-" ? average : `${average}%`} detail="Approved results this term" />
            <Metric label="Subjects" value={units.length} detail="Units currently assigned" />
            <Metric label="Fee balance" value={money(balance)} detail="Across fee invoices" />
            <Metric label="Fees paid" value={money(totalPaid)} detail={`Of ${money(totalDue)} invoiced`} />
          </div>
          <div className="dashboard-grid student-grid">
            <section className="panel">
              <div className="panel-title">
                <div>
                  <h3>Recent approved results</h3>
                  <p>Only marks approved by the school are shown.</p>
                </div>
                <button className="button secondary small" onClick={() => onOpen("My results")}>All results</button>
              </div>
              <div className="simple-list">
                {results.slice(0, 5).map((row) => (
                  <div className="assessment-row" key={rowKey(row)}>
                    <span className="simple-icon"><FiBookOpen aria-hidden="true" /></span>
                    <div className="simple-copy">
                      <strong>{get(row, "unitName", "UnitName", "unit_name")}</strong>
                      <span>{get(row, "gradeCode", "GradeCode") || get(term, "name", "Name")}</span>
                    </div>
                    <strong>{get(row, "score", "Score")}%</strong>
                  </div>
                ))}
                {!results.length && <p>No approved results are available for this term yet.</p>}
              </div>
            </section>
            <section className="panel">
              <div className="panel-title">
                <div>
                  <h3>Subjects</h3>
                  <p>Units assigned to this student.</p>
                </div>
                <button className="button secondary small" onClick={() => onOpen("My profile")}>Profile</button>
              </div>
              <div className="simple-list">
                {units.map((unit) => (
                  <div className="assessment-row" key={get(unit, "id", "ID")}>
                    <span className="simple-icon"><FiBookOpen aria-hidden="true" /></span>
                    <div className="simple-copy"><strong>{get(unit, "name", "Name")}</strong></div>
                  </div>
                ))}
                {!units.length && <p>No units are linked to this student yet.</p>}
              </div>
            </section>
          </div>
          <div className="info-note">
            <span>i</span> Payment history and invoices are available in{" "}
            <button className="text-button" onClick={() => onOpen("My fees")}>My fees</button>.
          </div>
        </>
      )}
    </>
  );
}

export function StudentResults({ school }) {
  const portal = usePortalStudents();
  const [terms, setTerms] = useState([]);
  const [selectedYear, setSelectedYear] = useState("");
  const [selectedTermID, setSelectedTermID] = useState("");
  const [results, setResults] = useState([]);
  const [error, setError] = useState("");
  const [termsLoading, setTermsLoading] = useState(true);
  const [resultsLoading, setResultsLoading] = useState(false);

  useEffect(() => {
    let alive = true;
    apiGet("/portal/terms")
      .then((data) => {
        if (!alive) return;
        const available = Array.isArray(data) ? data : [];
        setTerms(available);
        setSelectedYear("");
        setSelectedTermID("");
        setError("");
      })
      .catch((err) => alive && setError(message(err)))
      .finally(() => alive && setTermsLoading(false));
    return () => {
      alive = false;
    };
  }, []);

  const years = useMemo(
    () => [...new Set(terms.map((item) => String(get(item, "year", "Year"))).filter(Boolean))].sort((a, b) => Number(b) - Number(a)),
    [terms],
  );
  const yearTerms = useMemo(
    () => terms.filter((item) => String(get(item, "year", "Year")) === selectedYear),
    [terms, selectedYear],
  );
  const selectedTerm = terms.find((item) => String(get(item, "id", "ID")) === selectedTermID);

  useEffect(() => {
    if (!selectedTermID || !portal.selectedId) {
      setResults([]);
      return;
    }
    let alive = true;
    setResultsLoading(true);
    setError("");
    apiGet(
      `/portal/students/${portal.selectedId}/results?termid=${encodeURIComponent(selectedTermID)}&year=${encodeURIComponent(get(selectedTerm, "year", "Year"))}`,
    )
      .then((data) => alive && setResults(Array.isArray(data) ? data : []))
      .catch((e) => {
        if (alive) {
          setResults([]);
          setError(message(e));
        }
      })
      .finally(() => alive && setResultsLoading(false));
    return () => {
      alive = false;
    };
  }, [selectedTermID, selectedTerm, portal.selectedId]);

  function chooseYear(year) {
    setSelectedYear(year);
    setSelectedTermID("");
  }

  function downloadResultSlip() {
    if (!selectedYear) {
      setError("Choose a year first.");
      return;
    }
    if (!selectedTermID || !selectedTerm) {
      setError("Choose an exam term first.");
      return;
    }
    if (!results.length) {
      setError(`Results are not available for ${get(selectedTerm, "name", "Name")} ${get(selectedTerm, "year", "Year")}. Choose another year or exam term.`);
      return;
    }
    setError("");
    try {
      printBrandedReport({
        school,
        title: "Student result slip",
        subtitle: `${get(selectedTerm, "name", "Name")} ${get(selectedTerm, "year", "Year")} · ${get(portal.selected, "name") || "Student"}${get(portal.selected, "admissionNumber") ? ` · Admission ${get(portal.selected, "admissionNumber")}` : ""}`,
        columns: ["Unit", "Term", "Score", "CBC level"],
        rows: results.map((row) => [
          get(row, "unitName", "UnitName", "unit_name"),
          `${get(selectedTerm, "name", "Name")} ${get(selectedTerm, "year", "Year")}`,
          `${get(row, "score", "Score")}%`,
          get(row, "gradeCode", "GradeCode", "grade_code") || "—",
        ]),
        footer: "Unofficial results statement. An official record requires the school stamp and an authorised school official’s signature.",
      });
    } catch (e) {
      setError(message(e));
    }
  }

  if (portal.loading) return <div className="admin-loading">Loading portal...</div>;

  return (
    <>
      <header className="page-heading">
        <div>
          <span className="eyebrow">ACADEMIC PROGRESS</span>
          <h1>My results</h1>
          <p>
            {selectedTerm ? `${get(selectedTerm, "name", "Name")} ${get(selectedTerm, "year", "Year")}` : "Choose an academic term"} | Approved marks only.
          </p>
        </div>
      </header>
      <StudentSwitcher students={portal.students} selectedId={portal.selectedId} onSelect={portal.setSelectedId} />
      {(error || portal.error) && <div className="admin-notice error">{error || portal.error}</div>}
      {termsLoading ? (
        <div className="admin-loading">Loading academic terms...</div>
      ) : (
        <section className="panel">
          <div className="result-school-brand">
            {school?.logo ? <img src={school.logo} alt={`${school.name} logo`} /> : <span>{String(school?.name || "S").slice(0, 1).toUpperCase()}</span>}
            <div><strong>{school?.name || "Your school"}</strong><small>{school?.level || school?.location || "Official school results"}</small></div>
          </div>
          <div className="panel-title">
            <div>
              <h3>{get(portal.selected, "name") || "Student"}'s approved results</h3>
              <p>{results.length} result{results.length === 1 ? "" : "s"} for the selected term</p>
            </div>
            <div className="results-filters">
              <button className="button primary small" disabled={!selectedYear || !selectedTermID || resultsLoading || !results.length} onClick={downloadResultSlip}>Print / save result PDF</button>
              <label>
                Year{" "}
                <select id="results-year" name="resultsYear" value={selectedYear} onChange={(event) => chooseYear(event.target.value)}>
                  <option value="">Choose year</option>
                  {years.map((year) => <option key={year} value={year}>{year}</option>)}
                </select>
              </label>
              <label>
                Exam / Term{" "}
                <select id="results-term" name="resultsTerm" value={selectedTermID} onChange={(event) => setSelectedTermID(event.target.value)} disabled={!selectedYear}>
                  <option value="">Choose exam term</option>
                  {yearTerms.map((term) => (
                    <option key={get(term, "id", "ID")} value={get(term, "id", "ID")}>{get(term, "name", "Name")}</option>
                  ))}
                </select>
              </label>
            </div>
          </div>
          <div className="results-table">
            <div className="result-header">
              <span>UNIT</span><span>TERM</span><span>SCORE</span><span>CBC LEVEL</span>
            </div>
            {!selectedYear ? (
              <p className="empty-state">Choose a year and an exam term to view results.</p>
            ) : !selectedTermID ? (
              <p className="empty-state">Choose an exam term to view results for {selectedYear}.</p>
            ) : resultsLoading ? (
              <p className="empty-state">Loading results...</p>
            ) : results.length ? (
              results.map((row) => (
                <div className="result-table-row" key={rowKey(row)}>
                  <span>{get(row, "unitName", "UnitName", "unit_name")}</span>
                  <span>{get(selectedTerm, "name", "Name")} {get(selectedTerm, "year", "Year")}</span>
                  <span>{get(row, "score", "Score")}%</span>
                  <span>{get(row, "gradeCode", "GradeCode", "grade_code") || "—"}</span>
                </div>
              ))
            ) : (
              <p className="empty-state">Results are not available for {get(selectedTerm, "name", "Name")} {get(selectedTerm, "year", "Year")}. Choose another year or exam term.</p>
            )}
          </div>
        </section>
      )}
      <aside className="results-disclaimer" aria-label="Results disclaimer">
        <strong>Important notice</strong>
        <p>Results use the school's CBC grading bands. A dash means that no grading band currently covers the recorded score.</p>
        <p>This results statement is issued for information purposes only. It is unofficial and is not valid as an official school record unless it bears the school stamp and the signature of an authorised school official.</p>
      </aside>
    </>
  );
}

export function StudentPortalFees({ onNotify }) {
  const portal = usePortalStudents();
  const [accounts, setAccounts] = useState([]);
  const [payments, setPayments] = useState([]);
  const [revision, setRevision] = useState(0);
  const [selected, setSelected] = useState(null);
  const [amount, setAmount] = useState("");
  const [phoneNumber, setPhoneNumber] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!portal.selectedId) return;
    let current = true;
    let timer;
    setLoading(true);
    Promise.all([
      apiGet(`/portal/students/${portal.selectedId}/fees`),
      apiGet(`/portal/students/${portal.selectedId}/payments`),
    ])
      .then(([summary, history]) => {
        if (!current) return;
        setAccounts(Array.isArray(summary) ? summary : []);
        const records = Array.isArray(history) ? history : [];
        setPayments(records);
        if (records.some((payment) => String(rowKeyStatus(payment)).toLowerCase() === "pending")) {
          timer = window.setTimeout(() => setRevision((value) => value + 1), 15000);
        }
        setError("");
      })
      .catch((loadError) => current && setError(message(loadError)))
      .finally(() => current && setLoading(false));
    return () => {
      current = false;
      if (timer) window.clearTimeout(timer);
    };
  }, [portal.selectedId, revision]);

  function rowKeyStatus(payment) {
    return get(payment, "status", "Status");
  }

  async function startPayment(event) {
    event.preventDefault();
    if (!selected) return;
    const paymentAmount = Number(amount);
    const balance = Number(get(selected, "balance", "Balance") || 0);
    if (!Number.isInteger(paymentAmount) || paymentAmount < 1 || paymentAmount > balance) {
      setError(`Enter a whole KES amount between 1 and ${Math.floor(balance).toLocaleString("en-KE")}.`);
      return;
    }
    const normalizedPhone = phoneNumber.trim().replace(/[\s-]/g, "");
    if (!/^(?:254|0)(?:7|1)\d{8}$/.test(normalizedPhone)) {
      setError("Enter a valid Kenyan Safaricom number, e.g. 0712345678, 0112345678, or 254712345678.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const result = await apiPost(`/portal/students/${portal.selectedId}/payments`, {
        studentFeeAccountId: get(selected, "id", "ID"),
        amount: String(paymentAmount),
        method: "mpesa",
        phoneNumber: normalizedPhone,
      });
      setSelected(null);
      setPhoneNumber("");
      onNotify(get(result, "customerMessage", "message") || "M-Pesa prompt sent. Approve it on your phone.");
      setRevision((value) => value + 1);
    } catch (paymentError) {
      setError(message(paymentError));
      onNotify(message(paymentError), "error");
    } finally {
      setBusy(false);
    }
  }

  const totalDue = accounts.reduce((sum, row) => sum + Number(get(row, "amountDue", "AmountDue", "amount", "Amount") || 0), 0);
  const totalDiscount = accounts.reduce((sum, row) => sum + Number(get(row, "discountAmount", "DiscountAmount", "discount_amount") || 0), 0);
  const totalPaid = accounts.reduce((sum, row) => sum + Number(get(row, "amountPaid", "AmountPaid", "amount_paid") || 0), 0);
  const totalBalance = accounts.reduce((sum, row) => sum + Number(get(row, "balance", "Balance") || 0), 0);
  const visiblePayments = payments.filter((payment) => {
    const status = String(get(payment, "status", "Status")).toLowerCase();
    if (status === "completed") return true;
    if (status !== "pending") return false;
    const created = new Date(get(payment, "createdAt", "CreatedAt")).getTime();
    return Number.isFinite(created) && Date.now() - created < 60 * 60 * 1000;
  });
  const netDue = Math.max(0, totalDue - totalDiscount);
  const progress = netDue > 0 ? Math.min(100, Math.round((totalPaid / netDue) * 100)) : 0;

  if (portal.loading) return <div className="admin-loading">Loading fee account...</div>;

  return (
    <>
      <header className="page-heading">
        <div>
          <span className="eyebrow">SCHOOL ACCOUNT</span>
          <h1>My fees</h1>
          <p>View invoices and pay an outstanding balance with M-Pesa STK Push.</p>
        </div>
      </header>
      <StudentSwitcher students={portal.students} selectedId={portal.selectedId} onSelect={portal.setSelectedId} />
      {(error || portal.error) && (
        <div className="admin-notice error">
          {error || portal.error}
          {error && <button onClick={() => setError("")}>Dismiss</button>}
        </div>
      )}
      {loading ? (
        <FeeSkeleton />
      ) : (
        <>
          <div className="fee-student-summary">
            <div>
              <span>OUTSTANDING BALANCE</span>
              <strong>{money(totalBalance)}</strong>
              <small>Across {accounts.length} invoice{accounts.length === 1 ? "" : "s"}</small>
            </div>
            <div>
              <span>PAID</span>
              <strong>{money(totalPaid)}</strong>
              <small>Completed payments</small>
            </div>
            <div>
              <span>TOTAL INVOICED</span>
              <strong>{money(totalDue)}</strong>
              <small>All terms</small>
            </div>
            <div className="fee-progress">
              <div><span>Fees paid</span><b>{progress}%</b></div>
              <div className="mini-progress"><span style={{ width: `${progress}%` }} /></div>
              <small>{money(totalPaid)} of {money(netDue)}</small>
            </div>
          </div>
          <section className="panel invoice-section">
            <div className="panel-title">
              <div>
                <h3>Fee invoices</h3>
                <p>Each payment is linked to the invoice you select.</p>
              </div>
              <button className="button secondary small" onClick={() => setRevision((value) => value + 1)}>Refresh</button>
            </div>
            <div className="invoice-list">
              {accounts.map((account, index) => {
                const balance = Number(get(account, "balance", "Balance") || 0);
                const accountID = get(account, "id", "ID");
                return (
                  <article className="invoice-card" key={accountID || `invoice-${index}`}>
                    <div className="invoice-top">
                      <div>
                        <strong>{get(account, "termName", "TermName", "feeStructureName", "FeeStructureName") || `Invoice ${String(accountID).slice(0, 8)}`}</strong>
                        <span>Invoice balance</span>
                      </div>
                      <b>{money(balance)}</b>
                    </div>
                    <div className="invoice-summary">
                      <span>Paid {money(get(account, "amountPaid", "AmountPaid", "amount_paid") || 0)}</span>
                      {Number(get(account, "discountAmount", "DiscountAmount", "discount_amount") || 0) > 0 && (
                        <span title={get(account, "discountReason", "DiscountReason", "discount_reason") || undefined}>
                          Discount {money(get(account, "discountAmount", "DiscountAmount", "discount_amount"))}
                        </span>
                      )}
                      <strong>Total {money(get(account, "amountDue", "AmountDue", "amount") || 0)}</strong>
                      <button
                        className="button primary small"
                        disabled={balance < 1}
                        onClick={() => {
                          setSelected(account);
                          setAmount(String(Math.floor(balance)));
                          setError("");
                        }}
                      >
                        Pay with M-Pesa
                      </button>
                    </div>
                  </article>
                );
              })}
              {!accounts.length && <p className="empty-state">No fee invoices are linked to this student account yet.</p>}
            </div>
          </section>
          <section className="panel invoice-section">
            <div className="panel-title">
              <div>
                <h3>Payment history</h3>
                <p>M-Pesa attempts remain pending for up to one hour. Only confirmed payments stay in history after that.</p>
              </div>
            </div>
            <div className="payment-history">
              {visiblePayments.map((payment, index) => {
                const status = String(get(payment, "status", "Status"));
                return (
                  <div key={get(payment, "id", "ID") || `payment-${index}`}>
                    <span>
                      <strong>{money(get(payment, "amount", "Amount"))} - {get(payment, "method", "Method")}</strong>
                      <small>{get(payment, "transactionReference", "TransactionReference") || get(payment, "phoneNumber", "PhoneNumber") || "No receipt yet"}</small>
                    </span>
                    <span className={`status ${status.toLowerCase() === "completed" ? "active" : "pending"}`}>
                      <i />{status}
                    </span>
                    <small>{formatKenyaDate(get(payment, "createdAt", "CreatedAt"))}</small>
                  </div>
                );
              })}
              {!visiblePayments.length && <p>No successful or active payment attempts yet.</p>}
            </div>
          </section>
          <div className="info-note">
            <span>?</span> M-Pesa STK Push sends a prompt to the number you enter. Approve it on the phone; the invoice updates after Safaricom confirms payment.
          </div>
        </>
      )}
      {selected && (
        <div
          className="modal-backdrop"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget && !busy) setSelected(null);
          }}
        >
          <form className="modal" onSubmit={startPayment}>
            <button type="button" className="modal-close" onClick={() => setSelected(null)}><FiX /></button>
            <h2>Pay with M-Pesa</h2>
            <p>Enter the Safaricom number that should receive the STK prompt.</p>
            <label className="field-label">Amount (whole KES)</label>
            <input className="form-input" type="number" name="amount" min="1" max={get(selected, "balance", "Balance")} step="1" required value={amount} onChange={(event) => setAmount(event.target.value)} />
            <label className="field-label">M-Pesa phone number</label>
            <input className="form-input" type="tel" name="phoneNumber" placeholder="0712345678" autoComplete="tel" required value={phoneNumber} onChange={(event) => setPhoneNumber(event.target.value)} />
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" disabled={busy} onClick={() => setSelected(null)}>Cancel</button>
              <button className="button primary" disabled={busy}>{busy ? "Sending prompt..." : "Send STK prompt"}</button>
            </div>
          </form>
        </div>
      )}
    </>
  );
}

export function StudentProfile({ onNotify }) {
  const portal = usePortalStudents();
  const [profile, setProfile] = useState(null);
  const [units, setUnits] = useState([]);
  const [term, setTerm] = useState(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [changing, setChanging] = useState(false);
  const [passwordError, setPasswordError] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!portal.selectedId) return;
    let alive = true;
    setLoading(true);
    Promise.all([
      apiGet(`/portal/students/${portal.selectedId}`),
      apiGet(`/portal/students/${portal.selectedId}/units`),
      apiGet("/portal/terms"),
    ])
      .then(([profileRes, unitsRes, termsRes]) => {
        if (!alive) return;
        setProfile(profileRes);
        setUnits(Array.isArray(unitsRes) ? unitsRes : []);
        const terms = Array.isArray(termsRes) ? termsRes : [];
        setTerm(terms.find((item) => String(get(item, "status", "Status")).toLowerCase() === "active") || terms[0] || null);
        setError("");
      })
      .catch((err) => alive && setError(message(err)))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, [portal.selectedId]);

  async function changePassword(event) {
    event.preventDefault();
    setSaving(true);
    setPasswordError("");
    const form = new FormData(event.currentTarget);
    try {
      await apiPut("/me/password", {
        currentPassword: form.get("currentPassword"),
        newPassword: form.get("newPassword"),
      });
      setChanging(false);
      onNotify("Password updated");
    } catch (e) {
      setPasswordError(message(e));
    } finally {
      setSaving(false);
    }
  }

  if (portal.loading) return <div className="admin-loading">Loading profile...</div>;

  return (
    <>
      <header className="page-heading">
        <div>
          <span className="eyebrow">MY ACCOUNT</span>
          <h1>My profile</h1>
          <p>Student details, linked children and account settings.</p>
        </div>
      </header>
      <StudentSwitcher students={portal.students} selectedId={portal.selectedId} onSelect={portal.setSelectedId} />
      {(error || portal.error) && <div className="admin-notice error">{error || portal.error}</div>}
      {loading ? (
        <div className="admin-loading">Loading profile...</div>
      ) : (
        <div className="profile-layout">
          <section className="panel student-profile-card">
            <div className="student-profile-head">
              <div className="avatar avatar-peach large-avatar">
                {String(get(profile, "name") || "S").split(/\s+/).slice(0, 2).map((part) => part[0]).join("").toUpperCase()}
              </div>
              <div>
                <h2>{get(profile, "name") || "Student"}</h2>
                <span className="status active"><i />{get(profile, "status") || "Active"}</span>
              </div>
            </div>
            <div className="profile-details">
              {[
                ["Relationship", get(profile, "relationship") === "child" ? "Linked child (parent/guardian account)" : "Own student account"],
                ["Admission number", get(profile, "admissionNumber")],
                ["Class", get(profile, "className") || "Not assigned"],
                ["Current term", term ? `${get(term, "name", "Name")} ${get(term, "year", "Year")}` : "-"],
                ["Subjects", units.map((unit) => get(unit, "name", "Name")).join(", ") || "No units assigned"],
              ].map(([label, value]) => (
                <div key={label}>
                  <span>{label}</span>
                  <strong>{value || "-"}</strong>
                </div>
              ))}
            </div>
          </section>
          <section className="panel account-security">
            <h3>Account security</h3>
            <p>Keep your portal account secure by using a password only you know.</p>
            <div className="security-row">
              <span className="security-icon"><FiShield aria-hidden="true" /></span>
              <span>
                <strong>Password</strong>
                <small>Change your password regularly</small>
              </span>
              <button className="button secondary small" onClick={() => setChanging(true)}>Change</button>
            </div>
            <div className="security-tip">
              <span><FiStar aria-hidden="true" /></span>
              <p>If you forget your password, ask the school administrator to reset it. Your school records will stay safe.</p>
            </div>
          </section>
        </div>
      )}
      {changing && (
        <div className="modal-backdrop">
          <form className="modal" onSubmit={changePassword}>
            <button type="button" className="modal-close" onClick={() => setChanging(false)}><FiX aria-hidden="true" /></button>
            <h2>Change password</h2>
            <label className="field-label">Current password</label>
            <input className="form-input" type="password" name="currentPassword" required autoComplete="current-password" />
            <label className="field-label">New password</label>
            <input className="form-input" type="password" name="newPassword" required minLength="8" autoComplete="new-password" />
            <small>Use at least 8 characters with uppercase, lowercase, number, and special character.</small>
            {passwordError && <div className="login-error">{passwordError}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setChanging(false)}>Cancel</button>
              <button className="button primary" disabled={saving}>{saving ? "Saving..." : "Save password"}</button>
            </div>
          </form>
        </div>
      )}
    </>
  );
}
