import { useEffect, useState } from "react";
import { FiPlus, FiUserPlus } from "react-icons/fi";
import { apiGet, apiPost, apiPut } from "./api";
import SchoolSetup from "./SchoolSetup";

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
                    <td className="row-actions">
                      <button className="button secondary small" onClick={() => { setError(""); setDialog(guardian); }}>Edit children</button>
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
                    <td className="row-actions">
                      <button className="button secondary small" onClick={() => toggle(user)}>{user.active ? "Deactivate" : "Activate"}</button>
                      <button className="button secondary small" onClick={() => resetPassword(user)}>Reset password</button>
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

  useEffect(() => {
    let alive = true;
    apiGet("/school")
      .then((data) => alive && setProfile(data))
      .catch((err) => alive && setError(err.message || "Could not load school settings."))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, []);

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
    </>
  );
}
