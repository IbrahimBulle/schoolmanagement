import { useEffect, useState } from "react";
import {
  FiArchive, FiDatabase, FiDownload, FiPlus, FiRefreshCw, FiTrash2, FiUploadCloud, FiX,
} from "react-icons/fi";
import { apiDelete, apiDownload, apiGet, apiPost, apiPut, apiUpload } from "./api";
import { formatKenyaDate, formatKenyaDateTime } from "./time";

const money = (value) => `KES ${Number(value || 0).toLocaleString("en-KE", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
const dateOnly = (value) => (value ? formatKenyaDate(value) : "—");
const errText = (error) => error?.message || "Something went wrong.";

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

function Modal({ title, onClose, children }) {
  return (
    <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}>
      <div className="modal super-modal">
        <button type="button" className="modal-close" onClick={onClose}><FiX /></button>
        <h2>{title}</h2>
        {children}
      </div>
    </div>
  );
}

function useLoader(path) {
  const [data, setData] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    let alive = true;
    setLoading(true);
    apiGet(path)
      .then((result) => {
        if (!alive) return;
        setData(result);
        setError("");
      })
      .catch((err) => alive && setError(errText(err)))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, [path, revision]);
  return { data, loading, error, reload: () => setRevision((value) => value + 1) };
}

export default function SuperAdminWorkspace({ page, onNotify, onNavigate }) {
  switch (page) {
    case "Schools": return <SchoolsPage onNotify={onNotify} />;
    case "Administrators": return <AdminsPage onNotify={onNotify} />;
    case "Plans": return <PlansPage onNotify={onNotify} />;
    case "Invoices": return <InvoicesPage onNotify={onNotify} />;
    case "Payments": return <PaymentsPage onNotify={onNotify} />;
    case "M-Pesa": return <MpesaPage onNotify={onNotify} />;
    case "Paystack": return <PaystackPage onNotify={onNotify} />;
    case "Revenue": return <RevenuePage />;
    case "Activity": return <ActivityPage />;
    case "Backups": return <BackupsPage onNotify={onNotify} />;
    default: return <OverviewPage onNotify={onNotify} onNavigate={onNavigate} />;
  }
}

function OverviewPage({ onNotify, onNavigate }) {
  const { data, loading, error, reload } = useLoader("/superadmin/overview");
  if (loading) return <div className="admin-loading">Loading platform overview...</div>;
  if (error) return <div className="admin-notice error">{error}<button onClick={reload}>Retry</button></div>;
  const cards = [
    ["Schools", data?.schools, `${data?.activeSchools ?? 0} active · ${data?.suspendedSchools ?? 0} suspended`],
    ["Students", data?.students, "Across all schools"],
    ["Teachers", data?.teachers, "Across all schools"],
    ["School administrators", data?.admins, "School admin accounts"],
    ["Platform revenue", money(data?.totalRevenue), "Completed platform payments"],
    ["Outstanding invoices", money(data?.outstandingBalance), "Unpaid platform invoices"],
  ];
  return (
    <>
      <Heading eyebrow="PLATFORM OVERVIEW" title="Superadmin dashboard" subtitle="All schools, subscriptions and platform revenue." actions={<button className="button secondary" onClick={reload}><FiRefreshCw /> Refresh</button>} />
      <div className="stat-grid">
        {cards.map(([label, value, detail]) => (
          <div className="stat-card" key={label}>
            <span>{label}</span>
            <strong>{value ?? 0}</strong>
            <small>{detail}</small>
          </div>
        ))}
      </div>
      <div className="panel">
        <div className="panel-title"><div><h3>Platform billing is separate from school fees</h3><p>School fee payments stay inside each school. Platform invoices and payments here track subscriptions only.</p></div></div>
        <div className="row-actions">
          <button className="button primary" onClick={() => onNavigate?.("Schools")}>Manage schools</button>
          <button className="button secondary" onClick={() => onNavigate?.("Plans")}>Plans</button>
          <button className="button secondary" onClick={() => onNavigate?.("Invoices")}>Invoices</button>
          <button className="button secondary" onClick={() => onNavigate?.("Payments")}>Payments</button>
        </div>
      </div>
    </>
  );
}

function SchoolsPage({ onNotify }) {
  const schools = useLoader("/superadmin/schools");
  const plans = useLoader("/superadmin/plans");
  const [dialog, setDialog] = useState("");
  const [target, setTarget] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [lastCredentials, setLastCredentials] = useState(null);
  const [backingUp, setBackingUp] = useState("");
  const list = Array.isArray(schools.data) ? schools.data : [];
  const planList = Array.isArray(plans.data) ? plans.data : [];

  async function run(action, success) {
    setBusy(true);
    setError("");
    try {
      const result = await action();
      onNotify(success);
      setDialog("");
      schools.reload();
      return result;
    } catch (err) {
      setError(errText(err));
      return null;
    } finally {
      setBusy(false);
    }
  }

  async function createSchool(event) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const body = Object.fromEntries(form.entries());
    const result = await run(() => apiPost("/superadmin/schools", body), "School created");
    if (result?.admin) {
      setLastCredentials({ school: result.name, code: result.code, ...result.admin });
      onNotify(`School created. Admin default password: ${result.admin.defaultPassword}`);
    }
  }

  async function updateSchool(event) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const body = Object.fromEntries(form.entries());
    await run(() => apiPut(`/superadmin/schools/${target.id}`, body), "School updated");
  }

  async function addAdmin(event) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const body = Object.fromEntries(form.entries());
    const result = await run(() => apiPost(`/superadmin/schools/${target.id}/admin`, body), "School administrator created");
    if (result) setLastCredentials({ school: target.name, code: target.code, ...result });
  }

  async function quickBackup(school) {
    setBackingUp(school.id);
    try {
      const record = await apiPost("/superadmin/backups", { scope: "school", schoolId: school.id });
      if (record?.id) await apiDownload(`/superadmin/backups/${record.id}/download`, record.filename);
      onNotify(`Backup downloaded for ${school.name}`);
    } catch (err) {
      onNotify(errText(err), "error");
    } finally {
      setBackingUp("");
    }
  }

  async function toggleStatus(school) {
    const status = school.status === "active" ? "suspended" : "active";
    if (!window.confirm(`${status === "suspended" ? "Suspend" : "Reactivate"} ${school.name}?`)) return;
    await run(() => apiPost(`/superadmin/schools/${school.id}/status`, { status }), `School ${status}`);
  }

  return (
    <>
      <Heading
        eyebrow="PLATFORM"
        title="Schools"
        subtitle="Onboard schools, assign plans, manage subscriptions and school admins."
        actions={<button className="button primary" onClick={() => { setError(""); setDialog("create"); }}><FiPlus /> New school</button>}
      />
      {schools.error && <div className="admin-notice error">{schools.error}</div>}
      {lastCredentials && (
        <div className="admin-notice">
          <strong>Account ready:</strong> {lastCredentials.name} ({lastCredentials.phoneNumber}) at {lastCredentials.school} [{lastCredentials.code}] — default password <b>{lastCredentials.defaultPassword}</b>. The user must change it at first sign-in.
          <button onClick={() => setLastCredentials(null)}>Dismiss</button>
        </div>
      )}
      {schools.loading ? <div className="admin-loading">Loading schools...</div> : (
        <div className="table-panel">
          <div className="table-scroll">
            <table className="data-table">
              <thead>
                <tr><th>School</th><th>Code</th><th>Plan</th><th>Subscription</th><th>Setup</th><th>People</th><th>Outstanding</th><th>Status</th><th>Actions</th></tr>
              </thead>
              <tbody>
                {list.map((school) => (
                  <tr key={school.id}>
                    <td><strong>{school.name}</strong><small>{school.level}{school.location ? ` · ${school.location}` : ""}</small></td>
                    <td><code>{school.code}</code></td>
                    <td>{school.planName || "No plan"}<small>{school.planName ? money(school.planPrice) : ""}</small></td>
                    <td><span className="status pending"><i />{school.subscriptionStatus}</span><small>{school.subscriptionExpiresAt ? `Expires ${school.subscriptionExpiresAt}` : "No expiry"}</small></td>
                    <td>{school.setupCompleted ? "Complete" : "Pending"}</td>
                    <td>{school.students} students<small>{school.teachers} teachers · {school.admins} admins</small></td>
                    <td>{money(school.outstandingBalance)}</td>
                    <td><span className={`status ${school.status === "active" ? "active" : "pending"}`}><i />{school.status}</span></td>
                    <td>
                      <div className="row-actions">
                        <button className="button secondary small" onClick={() => { setError(""); setTarget(school); setDialog("edit"); }}>Edit</button>
                        <button className="button secondary small" onClick={() => { setError(""); setTarget(school); setDialog("admin"); }}>Add admin</button>
                        <button className="button secondary small" disabled={backingUp === school.id} onClick={() => quickBackup(school)}><FiDownload /> {backingUp === school.id ? "Backing up..." : "Backup"}</button>
                        <button className="button secondary small" onClick={() => toggleStatus(school)}>{school.status === "active" ? "Suspend" : "Activate"}</button>
                      </div>
                    </td>
                  </tr>
                ))}
                {!list.length && <tr><td colSpan={9}>No schools yet. Create the first school to begin onboarding.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {dialog === "create" && (
        <Modal title="Create a school" onClose={() => setDialog("")}>
          <p>Create the school, assign a plan and optionally create its first administrator.</p>
          <form className="stack-form" onSubmit={createSchool}>
            <label className="admin-field">School name *<input name="name" required maxLength={120} /></label>
            <label className="admin-field">School code * (lowercase letters, numbers, hyphens)<input name="code" required pattern="[a-z0-9][a-z0-9\-]{1,30}" placeholder="e.g. greenvalley" /></label>
            <div className="form-grid">
              <label className="admin-field">Level<input name="level" placeholder="e.g. Primary & Junior" /></label>
              <label className="admin-field">Location<input name="location" placeholder="Town or county" /></label>
              <label className="admin-field">Contact<input name="contact" placeholder="Phone or email" /></label>
              <label className="admin-field">Plan
                <select name="planId" defaultValue="">
                  <option value="">No plan</option>
                  {planList.map((plan) => <option key={plan.id} value={plan.id}>{plan.name} — {money(plan.price)}/{plan.billingCycle}</option>)}
                </select>
              </label>
              <label className="admin-field">Subscription status
                <select name="subscriptionStatus" defaultValue="trial">
                  <option value="trial">Trial</option><option value="active">Active</option><option value="past_due">Past due</option><option value="cancelled">Cancelled</option>
                </select>
              </label>
              <label className="admin-field">Subscription expiry<input name="subscriptionExpiresAt" type="date" /></label>
            </div>
            <h3>First school administrator</h3>
            <div className="form-grid">
              <label className="admin-field">Admin name *<input name="adminName" required /></label>
              <label className="admin-field">Admin phone *<input name="adminPhone" required placeholder="07XXXXXXXX" /></label>
              <label className="admin-field">Admin password (optional)
                <input name="adminPassword" type="text" placeholder="Leave blank for default password" autoComplete="off" />
              </label>
            </div>
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setDialog("")}>Cancel</button>
              <button className="button primary" disabled={busy}>{busy ? "Creating..." : "Create school"}</button>
            </div>
          </form>
        </Modal>
      )}

      {dialog === "edit" && target && (
        <Modal title={`Edit ${target.name}`} onClose={() => setDialog("")}>
          <form className="stack-form" onSubmit={updateSchool}>
            <label className="admin-field">School name *<input name="name" defaultValue={target.name} required /></label>
            <div className="form-grid">
              <label className="admin-field">Level<input name="level" defaultValue={target.level || ""} /></label>
              <label className="admin-field">Location<input name="location" defaultValue={target.location || ""} /></label>
              <label className="admin-field">Contact<input name="contact" defaultValue={target.contact || ""} /></label>
              <label className="admin-field">Plan
                <select name="planId" defaultValue={target.planId || ""}>
                  <option value="">No plan</option>
                  {planList.map((plan) => <option key={plan.id} value={plan.id}>{plan.name} — {money(plan.price)}/{plan.billingCycle}</option>)}
                </select>
              </label>
              <label className="admin-field">Subscription status
                <select name="subscriptionStatus" defaultValue={target.subscriptionStatus || "trial"}>
                  <option value="trial">Trial</option><option value="active">Active</option><option value="past_due">Past due</option><option value="cancelled">Cancelled</option>
                </select>
              </label>
              <label className="admin-field">Subscription expiry<input name="subscriptionExpiresAt" type="date" defaultValue={target.subscriptionExpiresAt || ""} /></label>
            </div>
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setDialog("")}>Cancel</button>
              <button className="button primary" disabled={busy}>{busy ? "Saving..." : "Save changes"}</button>
            </div>
          </form>
        </Modal>
      )}

      {dialog === "admin" && target && (
        <Modal title={`Add administrator to ${target.name}`} onClose={() => setDialog("")}>
          <form className="stack-form" onSubmit={addAdmin}>
            <label className="admin-field">Full name *<input name="name" required /></label>
            <label className="admin-field">Phone number *<input name="phoneNumber" required placeholder="07XXXXXXXX" /></label>
            <label className="admin-field">Password (optional)<input name="password" type="text" placeholder="Leave blank for default password" autoComplete="off" /></label>
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setDialog("")}>Cancel</button>
              <button className="button primary" disabled={busy}>{busy ? "Creating..." : "Create administrator"}</button>
            </div>
          </form>
        </Modal>
      )}
    </>
  );
}

function AdminsPage({ onNotify }) {
  const admins = useLoader("/superadmin/admins");
  const [error, setError] = useState("");
  const list = Array.isArray(admins.data) ? admins.data : [];

  async function toggle(admin) {
    try {
      await apiPut(`/superadmin/admins/${admin.id}/status`, { active: !admin.active });
      onNotify(admin.active ? "Administrator deactivated" : "Administrator activated");
      admins.reload();
    } catch (err) {
      onNotify(errText(err), "error");
    }
  }

  async function resetPassword(admin) {
    if (!window.confirm(`Reset password for ${admin.name}?`)) return;
    try {
      const result = await apiPost(`/superadmin/admins/${admin.id}/password/reset`);
      onNotify(`Password reset. Temporary password: ${result.defaultPassword}`);
    } catch (err) {
      onNotify(errText(err), "error");
    }
  }

  return (
    <>
      <Heading eyebrow="PLATFORM" title="School administrators" subtitle="Activate, deactivate or reset passwords for school admin accounts." />
      {admins.error && <div className="admin-notice error">{admins.error}</div>}
      {error && <div className="admin-notice error">{error}</div>}
      {admins.loading ? <div className="admin-loading">Loading administrators...</div> : (
        <div className="table-panel">
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>Name</th><th>Phone</th><th>School</th><th>Status</th><th>Created</th><th>Actions</th></tr></thead>
              <tbody>
                {list.map((admin) => (
                  <tr key={admin.id}>
                    <td><strong>{admin.name}</strong></td>
                    <td>{admin.phoneNumber}</td>
                    <td>{admin.schoolName}</td>
                    <td><span className={`status ${admin.active ? "active" : "pending"}`}><i />{admin.active ? "active" : "inactive"}</span></td>
                    <td>{dateOnly(admin.createdAt)}</td>
                    <td>
                      <div className="row-actions">
                        <button className="button secondary small" onClick={() => toggle(admin)}>{admin.active ? "Deactivate" : "Activate"}</button>
                        <button className="button secondary small" onClick={() => resetPassword(admin)}>Reset password</button>
                      </div>
                    </td>
                  </tr>
                ))}
                {!list.length && <tr><td colSpan={6}>No school administrators yet.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </>
  );
}

function PlansPage({ onNotify }) {
  const plans = useLoader("/superadmin/plans");
  const [dialog, setDialog] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const list = Array.isArray(plans.data) ? plans.data : [];

  async function save(event) {
    event.preventDefault();
    const body = Object.fromEntries(new FormData(event.currentTarget).entries());
    body.active = event.currentTarget.elements.active.checked;
    setBusy(true);
    setError("");
    try {
      if (dialog?.id) await apiPut(`/superadmin/plans/${dialog.id}`, body);
      else await apiPost("/superadmin/plans", body);
      onNotify("Plan saved");
      setDialog(null);
      plans.reload();
    } catch (err) {
      setError(errText(err));
    } finally {
      setBusy(false);
    }
  }

  async function remove(plan) {
    if (!window.confirm(`Delete plan "${plan.name}"?`)) return;
    try {
      await apiDelete(`/superadmin/plans/${plan.id}`);
      onNotify("Plan deleted");
      plans.reload();
    } catch (err) {
      onNotify(errText(err), "error");
    }
  }

  return (
    <>
      <Heading eyebrow="PLATFORM" title="Subscription plans" subtitle="Define the plans schools subscribe to." actions={<button className="button primary" onClick={() => { setError(""); setDialog({}); }}><FiPlus /> New plan</button>} />
      {plans.error && <div className="admin-notice error">{plans.error}</div>}
      {plans.loading ? <div className="admin-loading">Loading plans...</div> : (
        <div className="table-panel">
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>Plan</th><th>Price</th><th>Billing</th><th>Status</th><th>Actions</th></tr></thead>
              <tbody>
                {list.map((plan) => (
                  <tr key={plan.id}>
                    <td><strong>{plan.name}</strong><small>{plan.description}</small></td>
                    <td>{money(plan.price)}</td>
                    <td>{plan.billingCycle}</td>
                    <td><span className={`status ${plan.active ? "active" : "pending"}`}><i />{plan.active ? "active" : "inactive"}</span></td>
                    <td>
                      <div className="row-actions">
                        <button className="button secondary small" onClick={() => { setError(""); setDialog(plan); }}>Edit</button>
                        <button className="button secondary small" onClick={() => remove(plan)}><FiTrash2 /> Delete</button>
                      </div>
                    </td>
                  </tr>
                ))}
                {!list.length && <tr><td colSpan={5}>No subscription plans yet.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {dialog && (
        <Modal title={dialog.id ? "Edit plan" : "New plan"} onClose={() => setDialog(null)}>
          <form className="stack-form" onSubmit={save}>
            <label className="admin-field">Plan name *<input name="name" defaultValue={dialog.name || ""} required /></label>
            <label className="admin-field">Description<input name="description" defaultValue={dialog.description || ""} /></label>
            <div className="form-grid">
              <label className="admin-field">Price (KES) *<input name="price" defaultValue={dialog.price || ""} required placeholder="e.g. 12000" inputMode="decimal" /></label>
              <label className="admin-field">Billing cycle
                <select name="billingCycle" defaultValue={dialog.billingCycle || "monthly"}>
                  <option value="monthly">Monthly</option><option value="termly">Termly</option><option value="yearly">Yearly</option><option value="one_time">One time</option>
                </select>
              </label>
            </div>
            <label className="check-row"><input type="checkbox" name="active" defaultChecked={dialog.active ?? true} /> Active</label>
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setDialog(null)}>Cancel</button>
              <button className="button primary" disabled={busy}>{busy ? "Saving..." : "Save plan"}</button>
            </div>
          </form>
        </Modal>
      )}
    </>
  );
}

function InvoicesPage({ onNotify }) {
  const invoices = useLoader("/superadmin/invoices");
  const schools = useLoader("/superadmin/schools");
  const plans = useLoader("/superadmin/plans");
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const list = Array.isArray(invoices.data) ? invoices.data : [];
  const schoolList = Array.isArray(schools.data) ? schools.data : [];
  const planList = Array.isArray(plans.data) ? plans.data : [];

  async function create(event) {
    event.preventDefault();
    const body = Object.fromEntries(new FormData(event.currentTarget).entries());
    setBusy(true);
    setError("");
    try {
      await apiPost("/superadmin/invoices", body);
      onNotify("Invoice created");
      setOpen(false);
      invoices.reload();
    } catch (err) {
      setError(errText(err));
    } finally {
      setBusy(false);
    }
  }

  async function voidInvoice(invoice) {
    if (!window.confirm(`Void invoice "${invoice.description}"?`)) return;
    try {
      await apiPost(`/superadmin/invoices/${invoice.id}/void`);
      onNotify("Invoice voided");
      invoices.reload();
    } catch (err) {
      onNotify(errText(err), "error");
    }
  }

  return (
    <>
      <Heading eyebrow="PLATFORM BILLING" title="Subscription invoices" subtitle="Invoices sent to schools for their platform subscription." actions={<button className="button primary" onClick={() => { setError(""); setOpen(true); }}><FiPlus /> New invoice</button>} />
      {invoices.error && <div className="admin-notice error">{invoices.error}</div>}
      {invoices.loading ? <div className="admin-loading">Loading invoices...</div> : (
        <div className="table-panel">
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>School</th><th>Description</th><th>Amount</th><th>Paid</th><th>Balance</th><th>Due</th><th>Status</th><th>Actions</th></tr></thead>
              <tbody>
                {list.map((invoice) => (
                  <tr key={invoice.id}>
                    <td><strong>{invoice.schoolName}</strong><small>{invoice.planName}</small></td>
                    <td>{invoice.description}</td>
                    <td>{money(invoice.amount)}</td>
                    <td>{money(invoice.amountPaid)}</td>
                    <td>{money(invoice.balance)}</td>
                    <td>{invoice.dueDate || "—"}</td>
                    <td><span className={`status ${invoice.status === "paid" ? "active" : "pending"}`}><i />{invoice.status}</span></td>
                    <td>
                      <div className="row-actions">
                        {invoice.status === "pending" && <button className="button secondary small" onClick={() => voidInvoice(invoice)}>Void</button>}
                      </div>
                    </td>
                  </tr>
                ))}
                {!list.length && <tr><td colSpan={8}>No platform invoices yet.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {open && (
        <Modal title="Create subscription invoice" onClose={() => setOpen(false)}>
          <form className="stack-form" onSubmit={create}>
            <label className="admin-field">School *
              <select name="schoolId" required defaultValue="">
                <option value="" disabled>Choose a school</option>
                {schoolList.map((school) => <option key={school.id} value={school.id}>{school.name} ({school.code})</option>)}
              </select>
            </label>
            <label className="admin-field">Plan (optional)
              <select name="planId" defaultValue="">
                <option value="">No plan</option>
                {planList.map((plan) => <option key={plan.id} value={plan.id}>{plan.name}</option>)}
              </select>
            </label>
            <label className="admin-field">Description<input name="description" required placeholder="e.g. Term 1 subscription" /></label>
            <div className="form-grid">
              <label className="admin-field">Amount (KES) *<input name="amount" required inputMode="decimal" placeholder="12000" /></label>
              <label className="admin-field">Due date<input name="dueDate" type="date" /></label>
            </div>
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setOpen(false)}>Cancel</button>
              <button className="button primary" disabled={busy}>{busy ? "Creating..." : "Create invoice"}</button>
            </div>
          </form>
        </Modal>
      )}
    </>
  );
}

function PaymentsPage({ onNotify }) {
  const payments = useLoader("/superadmin/payments");
  const schools = useLoader("/superadmin/schools");
  const invoices = useLoader("/superadmin/invoices");
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [schoolFilter, setSchoolFilter] = useState("");
  const list = Array.isArray(payments.data) ? payments.data : [];
  const schoolList = Array.isArray(schools.data) ? schools.data : [];
  const invoiceList = Array.isArray(invoices.data) ? invoices.data : [];
  const filtered = schoolFilter ? list.filter((payment) => payment.schoolId === schoolFilter) : list;

  async function record(event) {
    event.preventDefault();
    const body = Object.fromEntries(new FormData(event.currentTarget).entries());
    setBusy(true);
    setError("");
    try {
      await apiPost("/superadmin/payments", body);
      onNotify("Platform payment recorded");
      setOpen(false);
      payments.reload();
      invoices.reload();
    } catch (err) {
      setError(errText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <Heading eyebrow="PLATFORM BILLING" title="Subscription payments" subtitle="Payments received from schools for platform subscriptions." actions={<button className="button primary" onClick={() => { setError(""); setOpen(true); }}><FiPlus /> Record payment</button>} />
      {payments.error && <div className="admin-notice error">{payments.error}</div>}
      <div className="filter-row">
        <label className="admin-field">Filter by school
          <select value={schoolFilter} onChange={(event) => setSchoolFilter(event.target.value)}>
            <option value="">All schools</option>
            {schoolList.map((school) => <option key={school.id} value={school.id}>{school.name}</option>)}
          </select>
        </label>
      </div>
      {payments.loading ? <div className="admin-loading">Loading payments...</div> : (
        <div className="table-panel">
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>School</th><th>Amount</th><th>Method</th><th>Reference</th><th>Status</th><th>Paid</th><th>Notes</th></tr></thead>
              <tbody>
                {filtered.map((payment) => (
                  <tr key={payment.id}>
                    <td><strong>{payment.schoolName}</strong></td>
                    <td>{money(payment.amount)}</td>
                    <td>{payment.method}</td>
                    <td>{payment.reference || "—"}</td>
                    <td><span className={`status ${payment.status === "completed" ? "active" : "pending"}`}><i />{payment.status}</span></td>
                    <td>{dateOnly(payment.paidAt)}</td>
                    <td>{payment.notes || "—"}</td>
                  </tr>
                ))}
                {!filtered.length && <tr><td colSpan={7}>No platform payments recorded yet.</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {open && (
        <Modal title="Record subscription payment" onClose={() => setOpen(false)}>
          <form className="stack-form" onSubmit={record}>
            <label className="admin-field">School *
              <select name="schoolId" required defaultValue="">
                <option value="" disabled>Choose a school</option>
                {schoolList.map((school) => <option key={school.id} value={school.id}>{school.name} ({school.code})</option>)}
              </select>
            </label>
            <label className="admin-field">Invoice (optional)
              <select name="invoiceId" defaultValue="">
                <option value="">No invoice</option>
                {invoiceList.filter((invoice) => invoice.status !== "void").map((invoice) => (
                  <option key={invoice.id} value={invoice.id}>{invoice.schoolName} — {invoice.description} (balance {money(invoice.balance)})</option>
                ))}
              </select>
            </label>
            <div className="form-grid">
              <label className="admin-field">Amount (KES) *<input name="amount" required inputMode="decimal" placeholder="5000" /></label>
              <label className="admin-field">Method
                <select name="method" defaultValue="bank">
                  <option value="bank">Bank</option><option value="cash">Cash</option><option value="mpesa">M-Pesa</option><option value="other">Other</option>
                </select>
              </label>
              <label className="admin-field">Reference<input name="reference" placeholder="e.g. BANK-001" /></label>
              <label className="admin-field">Paid date<input name="paidAt" type="date" /></label>
            </div>
            <label className="admin-field">Notes<input name="notes" /></label>
            {error && <div className="login-error">{error}</div>}
            <div className="modal-actions">
              <button type="button" className="button secondary" onClick={() => setOpen(false)}>Cancel</button>
              <button className="button primary" disabled={busy}>{busy ? "Saving..." : "Record payment"}</button>
            </div>
          </form>
        </Modal>
      )}
    </>
  );
}

function RevenuePage() {
  const revenue = useLoader("/superadmin/revenue");
  if (revenue.loading) return <div className="admin-loading">Loading revenue...</div>;
  if (revenue.error) return <div className="admin-notice error">{revenue.error}</div>;
  const data = revenue.data || {};
  const monthly = Array.isArray(data.monthly) ? data.monthly : [];
  const bySchool = Array.isArray(data.bySchool) ? data.bySchool : [];
  return (
    <>
      <Heading eyebrow="PLATFORM" title="Revenue" subtitle="Subscription revenue collected from schools." />
      <div className="stat-grid">
        <div className="stat-card"><span>Total revenue</span><strong>{money(data.totalRevenue)}</strong><small>All completed platform payments</small></div>
        <div className="stat-card"><span>This month</span><strong>{money(data.currentMonthRevenue)}</strong><small>Current calendar month</small></div>
        <div className="stat-card"><span>Last 30 days</span><strong>{money(data.last30DaysRevenue)}</strong><small>Recent collections</small></div>
        <div className="stat-card"><span>Outstanding</span><strong>{money(data.outstandingBalance)}</strong><small>Unpaid invoices</small></div>
      </div>
      <div className="split-grid">
        <section className="panel">
          <div className="panel-title"><div><h3>Monthly revenue</h3><p>Last 12 months</p></div></div>
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>Month</th><th>Total</th></tr></thead>
              <tbody>
                {monthly.map((row) => <tr key={row.month}><td>{row.month}</td><td>{money(row.total)}</td></tr>)}
                {!monthly.length && <tr><td colSpan={2}>No revenue yet.</td></tr>}
              </tbody>
            </table>
          </div>
        </section>
        <section className="panel">
          <div className="panel-title"><div><h3>Revenue by school</h3><p>Collected and outstanding</p></div></div>
          <div className="table-scroll">
            <table className="data-table">
              <thead><tr><th>School</th><th>Collected</th><th>Outstanding</th></tr></thead>
              <tbody>
                {bySchool.map((row) => <tr key={row.schoolId}><td>{row.schoolName}<small>{row.code}</small></td><td>{money(row.collected)}</td><td>{money(row.outstanding)}</td></tr>)}
                {!bySchool.length && <tr><td colSpan={3}>No schools yet.</td></tr>}
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </>
  );
}

function ActivityPage() {
  const activity = useLoader("/superadmin/activity?limit=200");
  const [filter, setFilter] = useState("");
  if (activity.loading) return <div className="admin-loading">Loading activity...</div>;
  if (activity.error) return <div className="admin-notice error">{activity.error}</div>;
  const list = (Array.isArray(activity.data) ? activity.data : []).filter((row) => !filter || String(row.schoolName || "").toLowerCase().includes(filter.toLowerCase()) || String(row.action || "").toLowerCase().includes(filter.toLowerCase()));
  return (
    <>
      <Heading eyebrow="PLATFORM" title="Activity log" subtitle="Audit trail of sign-ins, payments, backups and administrative actions." />
      <div className="filter-row">
        <label className="admin-field">Search<input value={filter} onChange={(event) => setFilter(event.target.value)} placeholder="Filter by school or action" /></label>
      </div>
      <div className="table-panel">
        <div className="table-scroll">
          <table className="data-table">
            <thead><tr><th>When</th><th>School</th><th>Actor</th><th>Role</th><th>Action</th><th>Entity</th><th>IP</th></tr></thead>
            <tbody>
              {list.map((row) => (
                <tr key={row.id}>
                  <td>{formatKenyaDateTime(row.createdAt)}</td>
                  <td>{row.schoolName || "Platform"}</td>
                  <td>{row.userName || "System"}</td>
                  <td>{row.actorRole}</td>
                  <td><strong>{row.action}</strong></td>
                  <td>{row.entityType}{row.entityId ? ` · ${String(row.entityId).slice(0, 8)}` : ""}</td>
                  <td>{row.ip}</td>
                </tr>
              ))}
              {!list.length && <tr><td colSpan={7}>No activity recorded yet.</td></tr>}
            </tbody>
          </table>
        </div>
      </div>
    </>
  );
}

function MpesaPage({ onNotify }) {
  const settings = useLoader("/superadmin/mpesa-settings");
  const [form, setForm] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!form && settings.data) {
      const data = settings.data;
      setForm({
        base: String(data.baseUrl || "").includes("api.safaricom.co.ke") ? "production" : "sandbox",
        shortcode: data.shortcode || "",
        passkey: data.passkey || "",
        consumerKey: data.consumerKey || "",
        consumerSecret: data.consumerSecret || "",
        callbackUrl: data.callbackUrl || "",
        callbackToken: data.callbackToken || "",
        transactionType: data.transactionType || "CustomerPayBillOnline",
      });
    }
  }, [settings.data, form]);

  async function save(event) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const saved = await apiPut("/superadmin/mpesa-settings", {
        ...form,
        baseUrl: form.base === "production" ? "https://api.safaricom.co.ke" : "https://sandbox.safaricom.co.ke",
      });
      setForm({
        base: String(saved.baseUrl || "").includes("api.safaricom.co.ke") ? "production" : "sandbox",
        shortcode: saved.shortcode || "",
        passkey: saved.passkey || "",
        consumerKey: saved.consumerKey || "",
        consumerSecret: saved.consumerSecret || "",
        callbackUrl: saved.callbackUrl || "",
        callbackToken: saved.callbackToken || "",
        transactionType: saved.transactionType || "CustomerPayBillOnline",
      });
      onNotify("M-Pesa settings saved");
    } catch (err) {
      setError(errText(err));
    } finally {
      setBusy(false);
    }
  }

  if (settings.loading) return <div className="admin-loading">Loading M-Pesa settings...</div>;
  if (settings.error) return <div className="admin-notice error">{settings.error}</div>;
  if (!form) return null;

  return (
    <>
      <Heading eyebrow="PLATFORM PAYMENTS" title="M-Pesa settings" subtitle="Your Safaricom Daraja keys. Schools use them to pay platform subscription invoices with M-Pesa." />
      <form className="panel stack-form" style={{ padding: 24 }} onSubmit={save}>
        <div className="form-grid">
          <label className="admin-field">Environment
            <select value={form.base} onChange={(event) => setForm({ ...form, base: event.target.value })}>
              <option value="sandbox">Sandbox (testing)</option>
              <option value="production">Production (live)</option>
            </select>
          </label>
          <label className="admin-field">Business shortcode<input value={form.shortcode} onChange={(event) => setForm({ ...form, shortcode: event.target.value })} placeholder="e.g. 174379" /></label>
          <label className="admin-field">Consumer key<input value={form.consumerKey} onChange={(event) => setForm({ ...form, consumerKey: event.target.value })} autoComplete="off" /></label>
          <label className="admin-field">Consumer secret<input value={form.consumerSecret} onChange={(event) => setForm({ ...form, consumerSecret: event.target.value })} autoComplete="off" /></label>
          <label className="admin-field">Passkey<input value={form.passkey} onChange={(event) => setForm({ ...form, passkey: event.target.value })} autoComplete="off" /></label>
          <label className="admin-field">Transaction type
            <select value={form.transactionType} onChange={(event) => setForm({ ...form, transactionType: event.target.value })}>
              <option value="CustomerPayBillOnline">Paybill (CustomerPayBillOnline)</option>
              <option value="CustomerBuyGoodsOnline">Till / Buy goods (CustomerBuyGoodsOnline)</option>
            </select>
          </label>
          <label className="admin-field">Callback URL<input value={form.callbackUrl} onChange={(event) => setForm({ ...form, callbackUrl: event.target.value })} placeholder="https://your-backend.example.com/payments/mpesa/callback" /></label>
          <label className="admin-field">Callback token<input value={form.callbackToken} onChange={(event) => setForm({ ...form, callbackToken: event.target.value })} /></label>
        </div>
        <p className="admin-help">The callback URL must be a public HTTPS address to this backend. The callback token is added to the callback URL as a query parameter and protects the callback from fake requests.</p>
        {error && <div className="login-error">{error}</div>}
        <div className="row-actions">
          <button className="button primary" disabled={busy}>{busy ? "Saving..." : "Save M-Pesa settings"}</button>
          <span className="status pending"><i />{settings.data?.configured ? "Platform M-Pesa is set up" : "Not set up yet"}</span>
        </div>
      </form>
    </>
  );
}

function PaystackPage({ onNotify }) {
  const settings = useLoader("/superadmin/paystack-settings");
  const [form, setForm] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!form && settings.data) {
      setForm({
        publicKey: settings.data.publicKey || "",
        secretKey: settings.data.secretKey || "",
      });
    }
  }, [settings.data, form]);

  async function save(event) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const saved = await apiPut("/superadmin/paystack-settings", form);
      setForm({
        publicKey: saved?.publicKey || "",
        secretKey: saved?.secretKey || "",
      });
      onNotify("Paystack settings saved");
    } catch (err) {
      setError(errText(err));
    } finally {
      setBusy(false);
    }
  }

  if (settings.loading) return <div className="admin-loading">Loading Paystack settings...</div>;
  if (settings.error) return <div className="admin-notice error">{settings.error}</div>;
  if (!form) return null;
  const configured = Boolean(form.publicKey.trim() && form.secretKey.trim());

  return (
    <>
      <Heading eyebrow="PLATFORM PAYMENTS" title="Paystack settings" subtitle="Your Paystack public and secret keys. Schools use them to pay platform subscription invoices with Paystack." />
      <form className="panel stack-form" style={{ padding: 24 }} onSubmit={save}>
        <div className="form-grid">
          <label className="admin-field">Public key<input value={form.publicKey} onChange={(event) => setForm({ ...form, publicKey: event.target.value })} placeholder="pk_test_... or pk_live_..." autoComplete="off" /></label>
          <label className="admin-field">Secret key<input value={form.secretKey} onChange={(event) => setForm({ ...form, secretKey: event.target.value })} placeholder="sk_test_... or sk_live_..." autoComplete="off" /></label>
        </div>
        <p className="admin-help">Copy these keys from your Paystack dashboard under Settings, then API Keys, and Website. The secret key must stay private.</p>
        {error && <div className="login-error">{error}</div>}
        <div className="row-actions">
          <button className="button primary" disabled={busy}>{busy ? "Saving..." : "Save Paystack settings"}</button>
          <span className="status pending"><i />{configured ? "Platform Paystack is set up" : "Not set up yet"}</span>
        </div>
      </form>
    </>
  );
}

function BackupsPage({ onNotify }) {
  const backups = useLoader("/superadmin/backups");
  const schools = useLoader("/superadmin/schools");
  const [scope, setScope] = useState("platform");
  const [schoolId, setSchoolId] = useState("");
  const [busy, setBusy] = useState(false);
  const [restoringId, setRestoringId] = useState("");
  const [restoreFile, setRestoreFile] = useState(null);
  const [restoreBusy, setRestoreBusy] = useState(false);
  const [fileInputKey, setFileInputKey] = useState(0);
  const list = Array.isArray(backups.data) ? backups.data : [];
  const schoolList = Array.isArray(schools.data) ? schools.data : [];
  const platformCount = list.filter((record) => record.scope === "platform").length;
  const schoolCount = list.length - platformCount;
  const totalBytes = list.reduce((sum, record) => sum + Number(record.sizeBytes || 0), 0);
  const sizeText = (bytes) => {
    const value = Number(bytes || 0);
    if (value >= 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(2)} MB`;
    return `${Math.max(1, Math.round(value / 1024))} KB`;
  };
  const stamp = (value) => formatKenyaDateTime(value);
  const canCreate = !busy && (scope === "platform" || Boolean(schoolId));

  async function create() {
    if (scope === "school" && !schoolId) {
      onNotify("Choose a school for a school backup", "error");
      return;
    }
    setBusy(true);
    try {
      const body = scope === "platform" ? { scope } : { scope, schoolId };
      await apiPost("/superadmin/backups", body);
      onNotify(scope === "platform" ? "Platform backup created" : "School backup created");
      backups.reload();
    } catch (err) {
      onNotify(errText(err), "error");
    } finally {
      setBusy(false);
    }
  }

  async function download(record) {
    try {
      await apiDownload(`/superadmin/backups/${record.id}/download`, record.filename);
    } catch (err) {
      onNotify(errText(err), "error");
    }
  }

  async function restoreFromFile() {
    if (!restoreFile) {
      onNotify("Choose a backup file first", "error");
      return;
    }
    const isDump = restoreFile.name.toLowerCase().endsWith(".dump");
    const message = isDump
      ? "Restoring a .dump file replaces the ENTIRE platform database (all schools, users, payments, invoices). Continue?"
      : "Restoring a .json file replaces all records for the school inside the file. Continue?";
    if (!window.confirm(message)) return;
    const form = new FormData();
    form.append("file", restoreFile);
    setRestoreBusy(true);
    try {
      await apiUpload("/superadmin/backups/restore-file", form);
      onNotify("Backup file restored successfully");
      setRestoreFile(null);
      setFileInputKey((value) => value + 1);
      backups.reload();
    } catch (err) {
      onNotify(errText(err), "error");
    } finally {
      setRestoreBusy(false);
    }
  }

  async function restore(record) {
    const message = record.scope === "platform"
      ? "Restoring the platform backup replaces the ENTIRE platform database (all schools, users, payments, invoices). Continue?"
      : `Restoring this school backup replaces all records for ${record.schoolName}. Continue?`;
    if (!window.confirm(message)) return;
    setBusy(true);
    setRestoringId(record.id);
    try {
      await apiPost(`/superadmin/backups/${record.id}/restore`);
      onNotify("Backup restored successfully");
      backups.reload();
    } catch (err) {
      onNotify(errText(err), "error");
    } finally {
      setBusy(false);
      setRestoringId("");
    }
  }

  return (
    <>
      <Heading eyebrow="PLATFORM TOOLS" title="Backups" subtitle="Create, download and restore platform or per-school backups. Keep up to 3 backups." actions={<button className="button secondary" onClick={backups.reload}><FiRefreshCw /> Refresh</button>} />
      {backups.error && <div className="admin-notice error">{backups.error}</div>}
      <div className="stat-grid backup-stats">
        <div className="stat-card"><span>Total backups</span><strong>{list.length}</strong><small>{list.length ? "Saved on the server" : "No backups yet"}</small></div>
        <div className="stat-card"><span>Platform backups</span><strong>{platformCount}</strong><small>Full database dumps</small></div>
        <div className="stat-card"><span>School backups</span><strong>{schoolCount}</strong><small>Single-school JSON exports</small></div>
        <div className="stat-card"><span>Total size</span><strong>{sizeText(totalBytes)}</strong><small>Space used by all backup files</small></div>
      </div>
      <section className="panel backup-create">
        <div className="panel-title">
          <div>
            <h3>Create a backup</h3>
            <p>Pick a scope, then create the backup. Platform backups use pg_dump. School backups export JSON records for one school only.</p>
          </div>
        </div>
        <div className="backup-scope-grid" role="radiogroup" aria-label="Backup scope">
          <button type="button" role="radio" aria-checked={scope === "platform"} className={`backup-scope${scope === "platform" ? " selected" : ""}`} onClick={() => setScope("platform")}>
            <span className="backup-scope-icon"><FiDatabase aria-hidden="true" /></span>
            <span className="backup-scope-copy">
              <strong>Entire platform</strong>
              <small>Full PostgreSQL database dump. Includes all schools, users, payments and invoices.</small>
            </span>
            <span className="backup-scope-check" aria-hidden="true" />
          </button>
          <button type="button" role="radio" aria-checked={scope === "school"} className={`backup-scope${scope === "school" ? " selected" : ""}`} onClick={() => setScope("school")}>
            <span className="backup-scope-icon"><FiArchive aria-hidden="true" /></span>
            <span className="backup-scope-copy">
              <strong>One school</strong>
              <small>JSON export of one school's records only. Smaller and faster to create.</small>
            </span>
            <span className="backup-scope-check" aria-hidden="true" />
          </button>
        </div>
        <div className="backup-create-footer">
          {scope === "school" ? (
            <label className="admin-field backup-school-field">School
              <select value={schoolId} onChange={(event) => setSchoolId(event.target.value)}>
                <option value="">Choose a school</option>
                {schoolList.map((school) => <option key={school.id} value={school.id}>{school.name} ({school.code})</option>)}
              </select>
            </label>
          ) : (
            <p className="backup-hint">This creates one full dump file for the whole platform.</p>
          )}
          <button className="button primary" onClick={create} disabled={!canCreate || restoreBusy}>
            <FiUploadCloud /> {busy ? (restoringId ? "Restoring backup..." : "Creating backup...") : "Create backup"}
          </button>
        </div>
      </section>
      <section className="panel backup-restore-file">
        <div className="panel-title">
          <div>
            <h3>Restore from a file</h3>
            <p>Upload a backup you downloaded earlier. A .dump file restores the whole platform. A .json file restores the school inside the file.</p>
          </div>
        </div>
        <div className="backup-file-row">
          <label className="admin-field backup-file-field">Backup file (.dump or .json)
            <input key={fileInputKey} type="file" accept=".dump,.json" onChange={(event) => setRestoreFile(event.target.files?.[0] || null)} />
          </label>
          <button className="button primary" onClick={restoreFromFile} disabled={!restoreFile || restoreBusy || busy}>
            <FiUploadCloud /> {restoreBusy ? "Restoring file..." : "Restore file"}
          </button>
        </div>
      </section>
      {backups.loading ? <div className="admin-loading">Loading backups...</div> : (
        <section className="panel backup-history">
          <div className="panel-title">
            <div>
              <h3>Backup history</h3>
              <p>{list.length} saved backup{list.length === 1 ? "" : "s"}. Newest backups appear first.</p>
            </div>
          </div>
          <div className="table-scroll">
            <table className="data-table backup-table">
              <thead><tr><th>Created</th><th>Scope</th><th>School</th><th>File</th><th>Size</th><th>Status</th><th>Actions</th></tr></thead>
              <tbody>
                {list.map((record) => {
                  const hasFile = record.status === "completed" && !String(record.filename || "").startsWith("restore-");
                  return (
                  <tr key={record.id}>
                    <td className="backup-date" data-label="Created">{stamp(record.createdAt)}</td>
                    <td data-label="Scope"><span className={`backup-badge ${record.scope}`}>{record.scope === "platform" ? "Platform" : "School"}</span></td>
                    <td data-label="School">{record.schoolName || "Entire platform"}</td>
                    <td data-label="File"><span className="backup-file" title={record.filename}>{record.filename}</span></td>
                    <td data-label="Size">{sizeText(record.sizeBytes)}</td>
                    <td data-label="Status"><span className={`status ${record.status === "completed" ? "active" : "pending"}`}><i />{record.status}</span>{record.error && <small>{record.error}</small>}</td>
                    <td data-label="Actions">
                      {hasFile ? (
                        <div className="row-actions">
                          <button className="button secondary small" onClick={() => download(record)}><FiDownload /> Download</button>
                          <button className="button secondary small" disabled={busy || restoreBusy} onClick={() => restore(record)}>
                            {restoringId === record.id ? "Restoring..." : "Restore"}
                          </button>
                        </div>
                      ) : (
                        <span className="backup-no-file">No file</span>
                      )}
                    </td>
                  </tr>
                  );
                })}
                {!list.length && (
                  <tr><td colSpan={7}><div className="backup-empty">No backups yet. Create the first backup above.</div></td></tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </>
  );
}
