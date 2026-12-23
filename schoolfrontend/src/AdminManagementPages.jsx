import { useEffect, useState } from "react";
import { FiPlus, FiUserPlus } from "react-icons/fi";
import { apiGet, apiPost, apiPut } from "./api";
import SchoolSetup from "./SchoolSetup";
import { formatKenyaDate } from "./time";

const get = (row, ...keys) => {
  for (const key of keys) {
    if (row?.[key] !== undefined && row?.[key] !== null) return row[key];
  }
  return "";
};

function Heading({ eyebrow, title, subtitle, actions }) {
  return (
    <div className="page-heading">
      <div>
        <div className="eyebrow">{eyebrow}</div>
        <h1>{title}</h1>
        <p>{subtitle}</p>
      </div>
      {actions && <div className="heading-actions">{actions}</div>}
    </div>
  );
}

// Guardians are portal accounts (role student without their own student record)
// linked to one or more children. Parents and students share one portal.
export function GuardiansPage({ onNotify }) {
  const [guardians, setGuardians] = useState([]);
  const [students, setStudents] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [dialog, setDialog] = useState("");
  const [saving, setSaving] = useState(false);
  const [credentials, setCredentials] = useState(null);

  async function load() {
    setLoading(true);
    try {
      const [guardianList, studentList] = await Promise.all([apiGet("/guardians"), apiGet("/students")]);
      setGuardians(Array.isArray(guardianList) ? guardianList : []);
      setStudents(Array.isArray(studentList) ? studentList : []);
      setError("");
    } catch (err) {
      setError(err.message || "Could not load guardians.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => { load(); }, []);

  async function createGuardian(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const studentIds = [...form.querySelectorAll('input[name="studentIds"]:checked')].map((input) => input.value);
    if (!studentIds.length) {
      setError("Select at least one child to link.");
      return;
    }
    setSaving(true);
    setError("");
    try {
      const result = await apiPost("/guardians", {
        name: String(data.get("name") || "").trim(),
        phoneNumber: String(data.get("phoneNumber") || "").trim(),
        studentIds,
      });
      setDialog("");
      setCredentials(result?.defaultPassword ? { name: result.name, phoneNumber: result.phoneNumber, password: result.defaultPassword } : null);
      onNotify(result?.defaultPassword ? `Guardian created. Default password: ${result.defaultPassword}` : "Guardian linked to selected children");
      await load();
    } catch (err) {
      setError(err.message || "Could not create guardian.");
    } finally {
      setSaving(false);
    }
  }

  async function updateLinks(event, guardian) {
    event.preventDefault();
    const form = event.currentTarget;
    const studentIds = [...form.querySelectorAll('input[name="studentIds"]:checked')].map((input) => input.value);
    setSaving(true);
    setError("");
    try {
      await apiPut(`/guardians/${guardian.id}/students`, { studentIds });
      setDialog("");
      onNotify("Guardian links updated");
      await load();
    } catch (err) {
      setError(err.message || "Could not update guardian links.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <Heading
        eyebrow="PORTAL & GUARDIANS"
        title="Guardians"
        subtitle="One portal for students and parents. Create a parent/guardian account and link it to their children."
        actions={<button className="button primary" onClick={() => { setError(""); setDialog("create"); }}><FiUserPlus /> New guardian</button>}
      />
      {error && !dialog && <div className="admin-notice error">{error}<button onClick={() => setError("")}>Dismiss</button></div>}
      {credentials && (
        <div className="admin-notice">
          <strong>Guardian account ready:</strong> {credentials.name} ({credentials.phoneNumber}) — default password <b>{credentials.password}</b>. The portal asks for a password change at first sign-in.
          <button onClick={() => setCredentials(null)}>Dismiss</button>
        </div>
      )}
      {loading ? <div className="admin-loading">Loading guardians...</div> : (
        <div className="table-panel">
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>Guardian</th><th>Phone (login)</th><th>Linked children</th><th>Status</th><th>Actions</th></tr></thead>
              <tbody>
                {guardians.map((guardian) => (
                  <tr key={guardian.id}>
                    <td><strong>{guardian.name}</strong></td>
                    <td>{guardian.phoneNumber || "—"}</td>
                    <td>
                      {(guardian.children || []).length ? guardian.children.map((child) => (
                        <span className="tag" key={child.studentId}>{child.studentName}{child.className ? ` · ${child.className}` : ""}</span>
                      )) : <small>No children linked</small>}
                    </td>
                    <td><span className={`status ${guardian.active ? "active" : "pending"}`}><i />{guardian.active ? "active" : "inactive"}</span></td>
                    <td>
                      <div className="row-actions">
                        <button className="button secondary small" onClick={() => { setError(""); setDialog(guardian); }}>Edit children</button>
                      </div>
                    </td>
                  </tr>
                ))}
                {!guardians.length && <tr><td colSpan={5}>No guardian accounts yet. Create one to give a parent access to their children's results and fees.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {dialog && (
        <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget && !saving) setDialog(""); }}>
          <form className="modal super-modal" onSubmit={(event) => (dialog === "create" ? createGuardian(event) : updateLinks(event, dialog))}>
            <button type="button" className="modal-close" onClick={() => setDialog("")}>×</button>
            <h2>{dialog === "create" ? "New parent / guardian account" : `Edit children for ${dialog.name}`}</h2>
            <p>
              {dialog === "create"
                ? "The guardian signs in with their phone number. If the phone already belongs to a guardian account, the selected children are added to it."
                : "Select every child this guardian should see in the portal."}
            </p>
            {dialog === "create" && (
              <div className="form-grid">
                <label className="admin-field">Full name *<input name="name" required /></label>
                <label className="admin-field">Phone number * (login)<input name="phoneNumber" required placeholder="07XXXXXXXX" /></label>
              </div>
            )}
            <fieldset className="student-picker">
              <legend>Children</legend>
              {students.map((student) => {
                const id = String(get(student, "id", "ID"));
                const linked = dialog === "create" || (dialog.children || []).some((child) => String(child.studentId) === id);
                return (
                  <label key={id} className="check-row">
                    <input type="checkbox" name="studentIds" value={id} defaultChecked={linked} />
                    <span>{get(student, "studentName", "StudentName", "name", "Name")}<small>{get(student, "admissionNumber", "AdmissionNumber")} · {get(student, "className", "ClassName") || "No class"}</small></span>
                  </label>
                );
              })}
              {!students.length && <p>No students in this school yet.</p>}
            </fieldset>
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setDialog("")} disabled={saving}>Cancel</button>
              <button className="button primary" disabled={saving}>{saving ? "Saving..." : dialog === "create" ? "Create guardian" : "Save children"}</button>
            </div>
          </form>
        </div>
      )}
    </>
  );
}

export function UsersPage({ onNotify }) {
  const [users, setUsers] = useState([]);
  const [roleFilter, setRoleFilter] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [dialog, setDialog] = useState(false);
  const [saving, setSaving] = useState(false);

  async function load() {
    setLoading(true);
    try {
      const data = await apiGet("/users");
      setUsers(Array.isArray(data) ? data : []);
      setError("");
    } catch (err) {
      setError(err.message || "Could not load users.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => { load(); }, []);

  const visible = roleFilter ? users.filter((user) => user.role === roleFilter) : users;

  async function createUser(event) {
    event.preventDefault();
    const data = Object.fromEntries(new FormData(event.currentTarget).entries());
    setSaving(true);
    setError("");
    try {
      const result = await apiPost("/register", data);
      setDialog(false);
      onNotify(`User created. Default password: ${result.defaultPassword}`);
      await load();
    } catch (err) {
      setError(err.message || "Could not create user.");
    } finally {
      setSaving(false);
    }
  }

  async function toggle(user) {
    try {
      await apiPut(`/users/${user.id}/status`, { active: !user.active });
      onNotify(user.active ? "User deactivated" : "User reactivated");
      await load();
    } catch (err) {
      onNotify(err.message || "Could not update user.", "error");
    }
  }

  async function resetPassword(user) {
    if (!window.confirm(`Reset password for ${user.name}?`)) return;
    try {
      const result = await apiPost(`/users/${user.id}/password/reset`);
      onNotify(`Password reset. Temporary password: ${result.defaultPassword}`);
    } catch (err) {
      onNotify(err.message || "Could not reset password.", "error");
    }
  }

  return (
    <>
      <Heading
        eyebrow="SCHOOL ACCESS"
        title="Users"
        subtitle="All administrator, teacher and portal (student/parent) accounts in this school."
        actions={<button className="button primary" onClick={() => { setError(""); setDialog(true); }}><FiPlus /> New user</button>}
      />
      {error && !dialog && <div className="admin-notice error">{error}<button onClick={() => setError("")}>Dismiss</button></div>}
      <div className="filter-row">
        <label className="admin-field">Filter by role
          <select value={roleFilter} onChange={(event) => setRoleFilter(event.target.value)}>
            <option value="">All roles</option>
            <option value="admin">Administrators</option>
            <option value="teacher">Teachers</option>
            <option value="student">Students / Parents (portal)</option>
          </select>
        </label>
      </div>
      {loading ? <div className="admin-loading">Loading users...</div> : (
        <div className="table-panel">
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>Name</th><th>Phone (login)</th><th>Role</th><th>Status</th><th>Actions</th></tr></thead>
              <tbody>
                {visible.map((user) => (
                  <tr key={user.id}>
                    <td><strong>{user.name}</strong></td>
                    <td>{user.phoneNumber || "—"}</td>
                    <td><span className="tag">{user.role === "student" ? "student / parent" : user.role === "admin" ? "administrator" : user.role}</span></td>
                    <td><span className={`status ${user.active ? "active" : "pending"}`}><i />{user.active ? "active" : "inactive"}</span></td>
                    <td>
                      <div className="row-actions">
                        <button className="button secondary small" onClick={() => toggle(user)}>{user.active ? "Deactivate" : "Activate"}</button>
                        <button className="button secondary small" onClick={() => resetPassword(user)}>Reset password</button>
                      </div>
                    </td>
                  </tr>
                ))}
                {!visible.length && <tr><td colSpan={5}>No users found.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {dialog && (
        <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget && !saving) setDialog(false); }}>
          <form className="modal" onSubmit={createUser}>
            <button type="button" className="modal-close" onClick={() => setDialog(false)}>×</button>
            <h2>New user account</h2>
            <p>A default password is generated and the user must change it at first sign-in. For students, create the student record from the Students page instead.</p>
            <label className="admin-field">Full name *<input name="name" required /></label>
            <label className="admin-field">Phone number *<input name="phoneNumber" required placeholder="07XXXXXXXX" /></label>
            <label className="admin-field">Role *
              <select name="role" defaultValue="teacher" required>
                <option value="teacher">Teacher</option>
                <option value="admin">Administrator</option>
                <option value="student">Student / Parent portal account</option>
              </select>
            </label>
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setDialog(false)} disabled={saving}>Cancel</button>
              <button className="button primary" disabled={saving}>{saving ? "Creating..." : "Create user"}</button>
            </div>
          </form>
        </div>
      )}
    </>
  );
}

export function SchoolSettingsPage({ school, onNotify, onSchoolChange }) {
  const [profile, setProfile] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [mpesa, setMpesa] = useState({ base: "sandbox", shortcode: "", passkey: "", consumerKey: "", consumerSecret: "", transactionType: "CustomerPayBillOnline" });
  const [mpesaBusy, setMpesaBusy] = useState(false);
  const [mpesaError, setMpesaError] = useState("");

  useEffect(() => {
    let alive = true;
    apiGet("/school")
      .then((data) => {
        if (!alive) return;
        setProfile(data);
        setMpesa({
          base: String(data?.mpesaBaseUrl || "").includes("api.safaricom.co.ke") ? "production" : "sandbox",
          shortcode: data?.mpesaShortcode || "",
          passkey: data?.mpesaPasskey || "",
          consumerKey: data?.mpesaConsumerKey || "",
          consumerSecret: data?.mpesaConsumerSecret || "",
          transactionType: data?.mpesaTransactionType || "CustomerPayBillOnline",
        });
      })
      .catch((err) => alive && setError(err.message || "Could not load school settings."))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, []);

  async function saveMpesa(event) {
    event.preventDefault();
    setMpesaBusy(true);
    setMpesaError("");
    try {
      const saved = await apiPut("/school", {
        name: profile.name,
        level: profile.level || "",
        location: profile.location || "",
        contact: profile.contact || "",
        logo: profile.logo || "",
        mpesaBaseUrl: mpesa.base === "production" ? "https://api.safaricom.co.ke" : "https://sandbox.safaricom.co.ke",
        mpesaShortcode: mpesa.shortcode,
        mpesaPasskey: mpesa.passkey,
        mpesaConsumerKey: mpesa.consumerKey,
        mpesaConsumerSecret: mpesa.consumerSecret,
        mpesaTransactionType: mpesa.transactionType || "CustomerPayBillOnline",
      });
      setProfile(saved);
      onNotify("M-Pesa settings saved");
    } catch (err) {
      setMpesaError(err.message || "Could not save M-Pesa settings.");
    } finally {
      setMpesaBusy(false);
    }
  }

  if (loading) return <div className="admin-loading">Loading school settings...</div>;
  if (error) return <div className="admin-notice error">{error}</div>;

  return (
    <>
      <Heading
        eyebrow="SCHOOL PROFILE"
        title="School settings"
        subtitle={`School code: ${profile?.code || school?.code || "—"} · Subscription: ${profile?.subscriptionStatus || "—"}${profile?.subscriptionExpiresAt ? ` (expires ${profile.subscriptionExpiresAt})` : ""}`}
      />
      <SchoolSetup
        embedded
        initialSchool={{
          name: profile?.name || "",
          level: profile?.level || "",
          location: profile?.location || "",
          contact: profile?.contact || "",
          logo: profile?.logo || "",
        }}
        onCancel={() => {}}
        onSave={async (data) => {
          const saved = await apiPut("/school", data);
          setProfile(saved);
          onNotify("School settings saved");
          if (onSchoolChange) await onSchoolChange();
        }}
      />
      <section className="panel" style={{ padding: 24, marginTop: 20 }}>
        <div className="panel-title" style={{ padding: 0 }}>
          <div>
            <h3>M-Pesa for school fees</h3>
            <p>Add your Safaricom Daraja keys. Students and parents use them to pay school fees with an M-Pesa prompt (STK push).</p>
          </div>
        </div>
        <form className="stack-form" onSubmit={saveMpesa} style={{ marginTop: 14 }}>
          <div className="form-grid">
            <label className="admin-field">Environment
              <select value={mpesa.base} onChange={(event) => setMpesa({ ...mpesa, base: event.target.value })}>
                <option value="sandbox">Sandbox (testing)</option>
                <option value="production">Production (live)</option>
              </select>
            </label>
            <label className="admin-field">Business shortcode<input value={mpesa.shortcode} onChange={(event) => setMpesa({ ...mpesa, shortcode: event.target.value })} placeholder="e.g. 174379" /></label>
            <label className="admin-field">Consumer key<input value={mpesa.consumerKey} onChange={(event) => setMpesa({ ...mpesa, consumerKey: event.target.value })} autoComplete="off" /></label>
            <label className="admin-field">Consumer secret<input value={mpesa.consumerSecret} onChange={(event) => setMpesa({ ...mpesa, consumerSecret: event.target.value })} autoComplete="off" /></label>
            <label className="admin-field">Passkey<input value={mpesa.passkey} onChange={(event) => setMpesa({ ...mpesa, passkey: event.target.value })} autoComplete="off" /></label>
            <label className="admin-field">Transaction type
              <select value={mpesa.transactionType} onChange={(event) => setMpesa({ ...mpesa, transactionType: event.target.value })}>
                <option value="CustomerPayBillOnline">Paybill (CustomerPayBillOnline)</option>
                <option value="CustomerBuyGoodsOnline">Till / Buy goods (CustomerBuyGoodsOnline)</option>
              </select>
            </label>
          </div>
          {mpesaError && <div className="login-error">{mpesaError}</div>}
          <div className="row-actions">
            <button className="button primary" disabled={mpesaBusy}>{mpesaBusy ? "Saving..." : "Save M-Pesa settings"}</button>
            <span className="status pending"><i />{profile?.mpesaConfigured ? "M-Pesa is set up" : "Not set up yet"}</span>
          </div>
        </form>
      </section>
    </>
  );
}

export function PlatformBillingPage({ onNotify }) {
  const [invoices, setInvoices] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [paying, setPaying] = useState(null);
  const [busy, setBusy] = useState(false);
  const [payError, setPayError] = useState("");
  const [paystackFor, setPaystackFor] = useState(null);
  const [paystackBusy, setPaystackBusy] = useState(false);
  const [paystackError, setPaystackError] = useState("");
  const [returnError, setReturnError] = useState("");
  const [message, setMessage] = useState("");

  function load() {
    setLoading(true);
    apiGet("/billing/platform-invoices")
      .then((data) => { setInvoices(Array.isArray(data) ? data : []); setError(""); })
      .catch((err) => setError(err.message || "Could not load invoices."))
      .finally(() => setLoading(false));
  }

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const reference = params.get("reference") || params.get("trxref");
    if (!reference) {
      load();
      return;
    }
    setMessage("Confirming your Paystack payment...");
    apiPost("/billing/platform-invoices/paystack/verify", { reference })
      .then((result) => {
        setMessage(result?.message || "Payment confirmed. Thank you.");
        onNotify("Paystack payment confirmed.");
      })
      .catch((err) => {
        setMessage("");
        setReturnError(err.message || "Could not confirm the Paystack payment.");
      })
      .finally(() => {
        params.delete("reference");
        params.delete("trxref");
        params.delete("paystack");
        const query = params.toString();
        window.history.replaceState({}, "", `${window.location.pathname}${query ? `?${query}` : ""}`);
        load();
      });
  }, []);

  async function pay(event) {
    event.preventDefault();
    const body = Object.fromEntries(new FormData(event.currentTarget).entries());
    setBusy(true);
    setPayError("");
    try {
      const result = await apiPost(`/billing/platform-invoices/${paying.id}/pay`, body);
      setMessage(result?.message || "M-Pesa prompt sent. Complete it on your phone.");
      setPaying(null);
      onNotify("M-Pesa prompt sent. Check your phone.");
      load();
    } catch (err) {
      setPayError(err.message || "Could not start the M-Pesa payment.");
    } finally {
      setBusy(false);
    }
  }

  async function payPaystack(event) {
    event.preventDefault();
    const body = Object.fromEntries(new FormData(event.currentTarget).entries());
    setPaystackBusy(true);
    setPaystackError("");
    try {
      const result = await apiPost(`/billing/platform-invoices/${paystackFor.id}/pay-paystack`, body);
      if (!result?.authorizationUrl) throw new Error("Paystack did not return a checkout link.");
      window.location.href = result.authorizationUrl;
    } catch (err) {
      setPaystackError(err.message || "Could not start the Paystack payment.");
      setPaystackBusy(false);
    }
  }

  return (
    <>
      <Heading eyebrow="PLATFORM BILLING" title="Platform billing" subtitle="Subscription invoices from the platform. Pay them with M-Pesa or Paystack." />
      {error && <div className="admin-notice error">{error}</div>}
      {returnError && <div className="admin-notice error">{returnError}<button onClick={() => setReturnError("")}>Dismiss</button></div>}
      {message && <div className="admin-notice">{message}<button onClick={() => setMessage("")}>Dismiss</button></div>}
      {loading ? <div className="admin-loading">Loading platform invoices...</div> : (
        <div className="table-panel">
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>Description</th><th>Plan</th><th>Amount</th><th>Paid</th><th>Balance</th><th>Due</th><th>Status</th><th>Actions</th></tr></thead>
              <tbody>
                {invoices.map((invoice) => (
                  <tr key={invoice.id}>
                    <td><strong>{invoice.description}</strong><small>{formatKenyaDate(invoice.createdAt)}</small></td>
                    <td>{invoice.planName || "—"}</td>
                    <td>KES {Number(invoice.amount || 0).toLocaleString("en-KE", { minimumFractionDigits: 2 })}</td>
                    <td>KES {Number(invoice.amountPaid || 0).toLocaleString("en-KE", { minimumFractionDigits: 2 })}</td>
                    <td>KES {Number(invoice.balance || 0).toLocaleString("en-KE", { minimumFractionDigits: 2 })}</td>
                    <td>{invoice.dueDate || "—"}</td>
                    <td><span className={`status ${invoice.status === "paid" ? "active" : "pending"}`}><i />{invoice.status}</span></td>
                    <td>
                      <div className="row-actions">
                        {invoice.status === "pending" && Number(invoice.balance) > 0 && (
                          <>
                            <button className="button primary small" onClick={() => { setPayError(""); setPaying(invoice); }}>Pay with M-Pesa</button>
                            <button className="button secondary small" onClick={() => { setPaystackError(""); setPaystackFor(invoice); }}>Pay with Paystack</button>
                          </>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
                {!invoices.length && <tr><td colSpan={8}>No platform invoices yet.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {paying && (
        <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget) setPaying(null); }}>
          <div className="modal super-modal">
            <button type="button" className="modal-close" onClick={() => setPaying(null)}>×</button>
            <h2>Pay {paying.description} with M-Pesa</h2>
            <p>Balance: KES {Number(paying.balance || 0).toLocaleString("en-KE", { minimumFractionDigits: 2 })}. Enter the phone number that will get the M-Pesa prompt.</p>
            <form className="stack-form" onSubmit={pay}>
              <label className="admin-field">Phone number *<input name="phoneNumber" required placeholder="07XXXXXXXX" defaultValue="" /></label>
              <label className="admin-field">Amount (KES) *<input name="amount" required inputMode="decimal" defaultValue={Math.floor(Number(paying.balance || 0))} /></label>
              {payError && <div className="login-error">{payError}</div>}
              <div className="modal-actions">
                <button type="button" className="button secondary" onClick={() => setPaying(null)}>Cancel</button>
                <button className="button primary" disabled={busy}>{busy ? "Sending prompt..." : "Send M-Pesa prompt"}</button>
              </div>
            </form>
          </div>
        </div>
      )}
      {paystackFor && (
        <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget) setPaystackFor(null); }}>
          <div className="modal super-modal">
            <button type="button" className="modal-close" onClick={() => setPaystackFor(null)}>×</button>
            <h2>Pay {paystackFor.description} with Paystack</h2>
            <p>Balance: KES {Number(paystackFor.balance || 0).toLocaleString("en-KE", { minimumFractionDigits: 2 })}. Paystack opens a secure card and mobile money checkout page. Enter the email address for your receipt.</p>
            <form className="stack-form" onSubmit={payPaystack}>
              <label className="admin-field">Email address *<input name="email" type="email" required placeholder="name@example.com" defaultValue="" /></label>
              <label className="admin-field">Amount (KES) *<input name="amount" required inputMode="decimal" defaultValue={Number(paystackFor.balance || 0).toFixed(2)} /></label>
              {paystackError && <div className="login-error">{paystackError}</div>}
              <div className="modal-actions">
                <button type="button" className="button secondary" onClick={() => setPaystackFor(null)}>Cancel</button>
                <button className="button primary" disabled={paystackBusy}>{paystackBusy ? "Opening Paystack..." : "Pay with Paystack"}</button>
              </div>
            </form>
          </div>
        </div>
      )}
    </>
  );
}
