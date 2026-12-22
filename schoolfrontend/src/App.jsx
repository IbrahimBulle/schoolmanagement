import { lazy, Suspense, useEffect, useRef, useState } from "react";
import {
  FiArrowRight, FiAward, FiBell, FiBookOpen, FiCheck, FiCreditCard, FiDatabase,
  FiDollarSign, FiFileText, FiGrid, FiLayers, FiMenu, FiMoreHorizontal,
  FiRepeat, FiSearch, FiSettings, FiShield, FiFeather, FiStar, FiSun,
  FiTrendingUp, FiUser, FiUsers, FiX,
} from "react-icons/fi";
import { AppShellSkeleton, FeeSkeleton } from "./Skeleton";
import {
  login as loginRequest,
  logout as logoutRequest,
  apiGet,
  apiPost,
  apiPut,
} from "./api";
// Workspaces load on demand so the login screen stays small and fast.
const AdminWorkspace = lazy(() => import("./AdminWorkspace"));
const AdminSetupWizard = lazy(() => import("./AdminSetupWizard"));
const SuperAdminWorkspace = lazy(() => import("./SuperAdminWorkspace"));
const LiveTeacherDashboard = lazy(() => import("./TeacherWorkspace").then((module) => ({ default: module.TeacherDashboard })));
const LiveTeacherClasses = lazy(() => import("./TeacherWorkspace").then((module) => ({ default: module.TeacherClasses })));
const LiveTeacherStudents = lazy(() => import("./TeacherWorkspace").then((module) => ({ default: module.TeacherStudents })));
const LiveGradebook = lazy(() => import("./TeacherWorkspace").then((module) => ({ default: module.Gradebook })));
const StudentDashboard = lazy(() => import("./StudentWorkspace").then((module) => ({ default: module.StudentDashboard })));
const StudentResults = lazy(() => import("./StudentWorkspace").then((module) => ({ default: module.StudentResults })));
const StudentPortalFees = lazy(() => import("./StudentWorkspace").then((module) => ({ default: module.StudentPortalFees })));
const StudentProfile = lazy(() => import("./StudentWorkspace").then((module) => ({ default: module.StudentProfile })));

const ROLES = ["admin", "teacher", "student", "superadmin"];

const navByRole = {
  admin: [
    {
      group: "OVERVIEW",
      items: [
        ["Overview", FiGrid],
        ["Students", FiUsers],
        ["Teachers", FiUser],
        ["Classes & units", FiBookOpen],
        ["Grading system", FiAward],
      ],
    },
    {
      group: "SCHOOL",
      items: [
        ["Academics", FiBookOpen],
        ["Fees & payments", FiDollarSign],
        ["Reports", FiFileText],
        ["Users", FiUser],
        ["Platform billing", FiCreditCard],
        ["School settings", FiSettings],
      ],
    },
  ],
  teacher: [
    {
      group: "TEACHING",
      items: [
        ["Overview", FiGrid],
        ["My classes", FiBookOpen],
        ["Gradebook", FiFileText],
        ["Students", FiUsers],
      ],
    },
  ],
  student: [
    {
      group: "MY SCHOOL",
      items: [
        ["Overview", FiGrid],
        ["My results", FiFileText],
        ["My fees", FiDollarSign],
        ["My profile", FiUser],
      ],
    },
  ],
  superadmin: [
    {
      group: "PLATFORM",
      items: [
        ["Overview", FiGrid],
        ["Schools", FiBookOpen],
        ["Administrators", FiUsers],
        ["Plans", FiLayers],
        ["Invoices", FiFileText],
        ["Payments", FiCreditCard],
        ["M-Pesa", FiCreditCard],
        ["Paystack", FiCreditCard],
        ["Revenue", FiTrendingUp],
        ["Activity", FiShield],
        ["Backups", FiDatabase],
      ],
    },
  ],
};

const roleLabels = {
  admin: "School administrator",
  teacher: "Teacher",
  student: "Student / Parent",
  superadmin: "Platform superadmin",
};

function Icon({ children, className = "" }) {
  return (
    <span className={`icon ${className}`} aria-hidden="true">
      {children}
    </span>
  );
}

function Toast({ toast, onDismiss }) {
  if (!toast) return null;
  return (
    <div className={`toast ${toast.type === "error" ? "toast-error" : ""}`} role={toast.type === "error" ? "alert" : "status"} aria-live={toast.type === "error" ? "assertive" : "polite"}>
      <span>{toast.type === "error" ? "!" : <FiCheck />}</span>
      {toast.message}
      <button type="button" aria-label="Dismiss notification" onClick={onDismiss}><FiX /></button>
    </div>
  );
}

function App() {
  const [role, setRole] = useState("admin");
  const [sidebarOpen, setSidebarOpen] = useState(() => window.innerWidth > 850);
  const [accountName, setAccountName] = useState("");
  const [page, setPage] = useState("Overview");
  const [search, setSearch] = useState("");
  const [modal, setModal] = useState("");
  const [toast, setToast] = useState(null);
  const toastTimer = useRef(null);
  const [login, setLogin] = useState(true);
  const [showPassword, setShowPassword] = useState(false);
  const [mustChangePassword, setMustChangePassword] = useState(false);
  const [school, setSchool] = useState({ name: "School management platform", level: "SCHOOL" });
  const [setupComplete, setSetupComplete] = useState(true);
  const [sessionLoading, setSessionLoading] = useState(true);

  function applySession(session) {
    if (!session || !ROLES.includes(session.role)) return false;
    setRole(session.role);
    setAccountName(session.name || "");
    setMustChangePassword(Boolean(session.mustChangePassword));
    if (session.school) {
      setSchool(session.school);
      setSetupComplete(session.role === "superadmin" ? true : Boolean(session.school.setupCompleted));
    } else {
      setSchool({ name: "School management platform", level: "PLATFORM" });
      setSetupComplete(true);
    }
    sessionStorage.setItem("schoolmanagement.session", JSON.stringify(session));
    setLogin(false);
    return true;
  }

  async function reloadSession() {
    try {
      const session = await apiGet("/session");
      return applySession(session);
    } catch {
      return false;
    }
  }

  useEffect(() => {
    let current = true;
    const sessionKey = "schoolmanagement.session";
    let cachedSession = null;
    try {
      cachedSession = JSON.parse(sessionStorage.getItem(sessionKey) || "null");
    } catch {
      sessionStorage.removeItem(sessionKey);
    }
    if (current && cachedSession && ROLES.includes(cachedSession.role)) {
      applySession(cachedSession);
    }
    apiGet("/session")
      .then((session) => {
        if (!current) return;
        if (!applySession(session)) {
          sessionStorage.removeItem(sessionKey);
          setLogin(true);
        }
      })
      .catch((error) => {
        if (!current || error.status !== 401) return;
        sessionStorage.removeItem(sessionKey);
        setAccountName("");
        setMustChangePassword(false);
        setLogin(true);
      })
      .finally(() => {
        if (current) setSessionLoading(false);
      });
    return () => {
      current = false;
    };
  }, []);

  function notify(message, type = "success") {
    if (toastTimer.current) window.clearTimeout(toastTimer.current);
    setToast({ message, type });
    toastTimer.current = window.setTimeout(() => {
      setToast(null);
      toastTimer.current = null;
    }, 3200);
  }

  async function handleLogin(credentials) {
    const result = await loginRequest(credentials);
    const authenticatedRole = result?.role || result?.Role;
    if (!ROLES.includes(authenticatedRole)) {
      throw new Error("The server returned an invalid account role.");
    }
    const name = result?.name || result?.Name || credentials.username || "";
    const needsPasswordChange = Boolean(result?.mustChangePassword);
    const nextSchool = result?.school
      ? { ...result.school, setupCompleted: result.school.setupCompleted ?? authenticatedRole !== "admin" }
      : { name: "School management platform", level: "PLATFORM" };
    setRole(authenticatedRole);
    setAccountName(name);
    setPage("Overview");
    setMustChangePassword(needsPasswordChange);
    setSchool(nextSchool);
    setSetupComplete(authenticatedRole === "admin" ? Boolean(result?.school?.setupCompleted) : true);
    sessionStorage.setItem("schoolmanagement.session", JSON.stringify({
      role: authenticatedRole,
      name,
      mustChangePassword: needsPasswordChange,
      school: result?.school || null,
    }));
    setLogin(false);
    // Pull the complete session (school profile, logo and setup state) right after login.
    try {
      const session = await apiGet("/session");
      applySession(session);
    } catch {
      // Keep login response values if the session fetch fails.
    }
    notify(needsPasswordChange ? "Please change your password to continue" : "Welcome back");
  }

  async function handleLogout() {
    try {
      await logoutRequest();
    } catch {
      // Clear the local view even if the session has already expired.
    }
    setLogin(true);
    setAccountName("");
    sessionStorage.removeItem("schoolmanagement.session");
    setPage("Overview");
    setModal("");
  }

  const displayName = accountName || roleLabels[role];
  const activeNav = navByRole[role];

  if (sessionLoading) {
    return <AppShellSkeleton />;
  }
  if (login)
    return (
      <>
        <LoginScreen
          onLogin={handleLogin}
          onNotify={notify}
          showPassword={showPassword}
          setShowPassword={setShowPassword}
          school={school}
        />
        <Toast toast={toast} onDismiss={() => { if (toastTimer.current) window.clearTimeout(toastTimer.current); toastTimer.current = null; setToast(null); }} />
      </>
    );
  if (mustChangePassword)
    return (
      <ChangePasswordScreen
        onSave={async (body) => {
          await apiPut("/me/password", body);
          setMustChangePassword(false);
          notify("Password updated");
        }}
        onLogout={handleLogout}
      />
    );

  const adminNeedsSetup = role === "admin" && !setupComplete;

  return (
    <div className={`app-shell ${sidebarOpen ? "sidebar-open" : "sidebar-closed"}`}>
      <aside className="sidebar" id="primary-sidebar">
        <div className="brand">
          <div className="brand-mark">
            <button
              className="sidebar-toggle"
              type="button"
              aria-label={sidebarOpen ? "Close sidebar" : "Open sidebar"}
              aria-expanded={sidebarOpen}
              aria-controls="primary-sidebar"
              title={sidebarOpen ? "Close sidebar" : "Open sidebar"}
              onClick={() => setSidebarOpen((open) => !open)}
            >
              <span aria-hidden="true">{sidebarOpen ? <FiX /> : <FiMenu />}</span>
            </button>
          </div>
          <div>
            {school.logo ? <img className="brand-logo" src={school.logo} alt="" /> : <><strong>{school.name}</strong><small>{school.level || "SCHOOL"}</small></>}
          </div>
        </div>
        <nav className="side-nav" aria-label="Main navigation">
          {activeNav.map((section) => (
            <div className="nav-section" key={section.group}>
              <div className="nav-heading">{section.group}</div>
              {section.items.map(([label, IconComponent]) => (
                <button
                  key={label}
                  onClick={() => {
                    setPage(label);
                    if (window.innerWidth <= 850) setSidebarOpen(false);
                  }}
                  className={`nav-item ${page === label ? "selected" : ""}`}
                >
                  <Icon><IconComponent /></Icon>
                  <span>{label}</span>
                </button>
              ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <button
            className="profile-switch"
            onClick={() => setModal("account")}
          >
            <div className="avatar avatar-dark">
              {displayName.split(/\s+/).slice(0, 2).map((part) => part[0]).join("").toUpperCase()}
            </div>
            <div className="profile-text">
              <strong>{displayName}</strong>
              <small>{roleLabels[role]}</small>
            </div>
            <span className="more"><FiMoreHorizontal /></span>
          </button>
        </div>
      </aside>
      {sidebarOpen && window.innerWidth <= 850 && (
        <button
          className="sidebar-backdrop"
          type="button"
          aria-label="Close sidebar"
          onClick={() => setSidebarOpen(false)}
        />
      )}

      <main className="main-area">
        <header className="topbar">
          <button
            className="topbar-menu"
            type="button"
            aria-label="Open navigation menu"
            onClick={() => setSidebarOpen(true)}
          >
            <FiMenu />
          </button>
          <div className="crumb">
            Workspace <span>/</span> <strong>{adminNeedsSetup ? "School setup" : page}</strong>
          </div>
          <div className="top-actions">
            <label className="search-box">
              <Icon><FiSearch /></Icon>
              <input
                id="workspace-search"
                name="workspaceSearch"
                placeholder="Search anything..."
                value={search}
                onChange={(event) => setSearch(event.target.value)}
              />
              <kbd>Ctrl K</kbd>
            </label>
            <button
              className="icon-button"
              aria-label="Notifications"
              onClick={() => notify("You are all caught up")}
            >
              <span><FiBell /></span>
              <i />
            </button>
            <div className="top-divider" />
            <div className="role-chip">
              <span className={`role-dot ${role}`} />
              {roleLabels[role]}
            </div>
          </div>
        </header>

        <div className="content">
          <Suspense fallback={<div className="admin-loading">Loading workspace...</div>}>
          {adminNeedsSetup && (
            <AdminSetupWizard
              onNotify={notify}
              onDone={async () => {
                await reloadSession();
                setPage("Overview");
                notify("School setup complete");
              }}
              onLogout={handleLogout}
            />
          )}
          {role === "admin" && !adminNeedsSetup && (
            <AdminWorkspace
              page={page}
              search={search}
              onNotify={notify}
              school={school}
              onSchoolChange={async () => { await reloadSession(); }}
            />
          )}
          {role === "teacher" && page === "Overview" && (
            <LiveTeacherDashboard onOpen={setPage} />
          )}
          {role === "teacher" && page === "My classes" && <LiveTeacherClasses />}
          {role === "teacher" && page === "Gradebook" && <LiveGradebook />}
          {role === "teacher" && page === "Students" && <LiveTeacherStudents />}
          {role === "student" && page === "Overview" && <StudentDashboard onOpen={setPage} />}
          {role === "student" && page === "My results" && <StudentResults school={school} />}
          {role === "student" && page === "My fees" && <StudentPortalFees onNotify={notify} />}
          {role === "student" && page === "My profile" && <StudentProfile onNotify={notify} />}
          {role === "superadmin" && <SuperAdminWorkspace page={page} onNotify={notify} onNavigate={setPage} />}
          </Suspense>
          <footer className="footer">
            <span>&copy; {new Date().getFullYear()} {school.name}</span>
            <nav aria-label="Footer links">
              <button onClick={() => setModal("account")}>Account</button>
              <span aria-hidden="true">&middot;</span>
              <button onClick={handleLogout}>Sign out</button>
            </nav>
          </footer>
        </div>
      </main>

      {toast && (
        <div className={`toast ${toast.type === "error" ? "toast-error" : ""}`} role={toast.type === "error" ? "alert" : "status"} aria-live={toast.type === "error" ? "assertive" : "polite"}>
          <span>{toast.type === "error" ? "!" : <FiCheck />}</span>
          {toast.message}
          <button type="button" aria-label="Dismiss notification" onClick={() => { if (toastTimer.current) window.clearTimeout(toastTimer.current); toastTimer.current = null; setToast(null); }}><FiX /></button>
        </div>
      )}
      {modal && (
        <Modal
          role={role}
          accountName={accountName}
          onClose={() => setModal("")}
          onNotify={notify}
          onLogout={handleLogout}
        />
      )}
    </div>
  );
}

function LoginScreen({ onLogin, onNotify, showPassword, setShowPassword, school }) {
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [bootstrapAvailable, setBootstrapAvailable] = useState(false);
  const [bootstrapMode, setBootstrapMode] = useState(false);

  useEffect(() => {
    let active = true;
    apiGet("/superadmin/bootstrap/status")
      .then((status) => {
        if (active) setBootstrapAvailable(Boolean(status?.available));
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  async function submit(event) {
    event.preventDefault();
    setError("");
    setSubmitting(true);
    const form = new FormData(event.currentTarget);
    try {
      if (bootstrapMode) {
        const name = String(form.get("bootstrapName") || "").trim();
        const phoneNumber = String(form.get("bootstrapPhoneNumber") || "").trim();
        const password = String(form.get("password") || "");
        if (password !== String(form.get("confirmPassword") || "")) {
          throw new Error("The passwords do not match.");
        }
        await apiPost("/superadmin/bootstrap", { name, phoneNumber, password });
        setBootstrapAvailable(false);
        await onLogin({ username: phoneNumber, password, schoolCode: "" });
        return;
      }
      await onLogin({
        username: String(form.get("username") || "").trim(),
        password: String(form.get("password") || ""),
        schoolCode: String(form.get("schoolCode") || "").trim(),
      });
    } catch (loginError) {
      const message = loginError.status === 401
        ? "Sign-in failed. Check your details and try again."
        : loginError.message || "Unable to sign in. Check your details and try again.";
      setError(message);
      onNotify(message, "error");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="login-screen">
      <div className="login-side">
        <div className="brand">
          <div className="brand-mark">
            <FiBookOpen aria-hidden="true" />
          </div>
          <div>
            {school.logo ? <img className="brand-logo" src={school.logo} alt="" /> : <><strong>{school.name}</strong><small>{school.level || "SCHOOL"}</small></>}
          </div>
        </div>
        <div className="login-art">
          <div className="login-orbit orbit-one" />
          <div className="login-orbit orbit-two" />
          <div className="login-sun"><FiSun aria-hidden="true" /></div>
          <div className="login-book"><FiBookOpen aria-hidden="true" /></div>
          <span className="login-plant"><FiFeather aria-hidden="true" /></span>
          <span className="login-spark"><FiStar aria-hidden="true" /></span>
        </div>
        <div className="login-quote">
          <h2>
            A brighter future
            <br />
            starts <em>here.</em>
          </h2>
          <p>One school community, learning and growing together.</p>
          <div className="login-dots">
            <i />
            <i />
            <i />
          </div>
        </div>
        <small className="login-copyright">
          &copy; {new Date().getFullYear()} {school.name}{school.location ? ` · ${school.location}` : ""}
        </small>
      </div>
      <div className="login-form-side">
        <div className="login-top">{school.name}</div>
        <form className="login-form" onSubmit={submit}>
          <div className="eyebrow">{bootstrapMode ? "FIRST-TIME SETUP" : "WELCOME BACK"}</div>
          <h1>{bootstrapMode ? "Create the platform superadmin" : "Sign in to your account"}</h1>
          <p>{bootstrapMode ? "Set up the one-time platform superadmin account. This option closes after the account is created." : "Enter your details to access your school workspace."}</p>
          {bootstrapMode ? (
            <>
              <label className="field-label" htmlFor="bootstrap-name">Full name</label>
              <input id="bootstrap-name" name="bootstrapName" className="form-input" autoComplete="name" required />
              <label className="field-label" htmlFor="bootstrap-phone">Phone number</label>
              <input id="bootstrap-phone" name="bootstrapPhoneNumber" className="form-input" type="tel" autoComplete="tel" placeholder="e.g. 0799000000" required />
              <label className="field-label" htmlFor="bootstrap-password">Password</label>
              <div className="password-field">
                <input id="bootstrap-password" name="password" className="form-input" type={showPassword ? "text" : "password"} autoComplete="new-password" minLength="8" required />
              </div>
              <label className="field-label" htmlFor="bootstrap-confirm">Confirm password</label>
              <input id="bootstrap-confirm" name="confirmPassword" className="form-input" type="password" autoComplete="new-password" minLength="8" required />
              <small className="login-hint">Use uppercase and lowercase letters, a number, and a symbol.</small>
            </>
          ) : (
            <>
              <label className="field-label" htmlFor="username">Phone number or admission number</label>
              <input name="username" className="form-input" id="username" autoComplete="username" placeholder="e.g. 0712345678 or ADM-2026-0001" required />
              <label className="field-label" htmlFor="school-code">School code (optional)</label>
              <input name="schoolCode" className="form-input" id="school-code" autoComplete="organization" placeholder="e.g. northstar" />
              <div className="field-heading">
                <label className="field-label" htmlFor="password">Password</label>
              </div>
              <div className="password-field">
                <input name="password" className="form-input" id="password" type={showPassword ? "text" : "password"} autoComplete="current-password" placeholder="Password" required />
                <button type="button" onClick={() => setShowPassword(!showPassword)}>{showPassword ? "Hide" : "Show"}</button>
              </div>
            </>
          )}
          <div className="login-options">
            <span className="login-hint">
              {bootstrapMode ? "This creates the platform owner account." : "Enter the school code only if your phone number is used in more than one school."}
            </span>
            {!bootstrapMode && <button type="button" onClick={() => setError("Please contact your school administrator to reset your password.")}>Forgot password?</button>}
          </div>
          {error && (
            <div className="login-error" role="alert">
              {error}
            </div>
          )}
          <button className="button primary login-submit" type="submit" disabled={submitting}>
            {submitting ? "Please wait..." : (<>{bootstrapMode ? "Create superadmin" : "Sign in"} <FiArrowRight aria-hidden="true" /></>)}
          </button>
          <div className="login-divider">
            <span />
            {bootstrapMode ? "one-time platform setup" : "secure school access"}
            <span />
          </div>
          {bootstrapAvailable && (
            <button
              type="button"
              className="help-login"
              onClick={() => {
                setBootstrapMode((mode) => !mode);
                setError("");
              }}
            >
              {bootstrapMode ? "Back to sign in" : "Set up the platform superadmin"}
            </button>
          )}
          <button
            type="button"
            className="help-login"
            onClick={() => setError("Please contact your school administrator for help signing in.")}
          >
            Having trouble signing in? <b>Contact your school administrator</b>
          </button>
        </form>
      </div>
    </div>
  );
}

function ChangePasswordScreen({ onSave, onLogout }) {
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [showCurrent, setShowCurrent] = useState(false);
  const [showNew, setShowNew] = useState(false);
  const [showConfirm, setShowConfirm] = useState(false);
  async function submit(event) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const currentPassword = String(form.get("currentPassword") || "");
    const newPassword = String(form.get("newPassword") || "");
    if (newPassword !== form.get("confirmPassword")) {
      setError("The new passwords do not match.");
      return;
    }
    setSaving(true);
    setError("");
    try {
      await onSave({ currentPassword, newPassword });
    } catch (saveError) {
      setError(saveError.message || "Could not update password.");
    } finally {
      setSaving(false);
    }
  }
  return (
    <div className="login-screen">
      <div className="login-form-side">
        <form className="login-form" onSubmit={submit}>
          <div className="eyebrow">ACCOUNT SECURITY</div>
          <h1>Choose a new password</h1>
          <p>This is your first sign-in or your password was reset. Update it to continue.</p>
          <label className="field-label">Current password</label>
          <div className="password-field">
            <input className="form-input" name="currentPassword" type={showCurrent ? "text" : "password"} required autoComplete="current-password" />
            <button type="button" className="password-toggle" aria-label={showCurrent ? "Hide current password" : "Show current password"} aria-pressed={showCurrent} onClick={() => setShowCurrent((show) => !show)}>{showCurrent ? "Hide" : "Show"}</button>
          </div>
          <label className="field-label">New password</label>
          <div className="password-field">
            <input className="form-input" name="newPassword" type={showNew ? "text" : "password"} required minLength="8" autoComplete="new-password" />
            <button type="button" className="password-toggle" aria-label={showNew ? "Hide new password" : "Show new password"} aria-pressed={showNew} onClick={() => setShowNew((show) => !show)}>{showNew ? "Hide" : "Show"}</button>
          </div>
          <label className="field-label">Confirm new password</label>
          <div className="password-field">
            <input className="form-input" name="confirmPassword" type={showConfirm ? "text" : "password"} required minLength="8" autoComplete="new-password" />
            <button type="button" className="password-toggle" aria-label={showConfirm ? "Hide password confirmation" : "Show password confirmation"} aria-pressed={showConfirm} onClick={() => setShowConfirm((show) => !show)}>{showConfirm ? "Hide" : "Show"}</button>
          </div>
          {error && <div className="login-error">{error}</div>}
          <button className="button primary login-submit" disabled={saving}>{saving ? "Updating..." : "Update password"}</button>
          <button type="button" className="help-login" onClick={onLogout}>Sign out</button>
        </form>
      </div>
    </div>
  );
}

function Modal({ role, accountName, onClose, onLogout }) {
  return (
    <div
      className="modal-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div className="modal">
        <button type="button" className="modal-close" onClick={onClose}><FiX /></button>
        <div className="modal-icon"><FiSettings aria-hidden="true" /></div>
        <h2>Account settings</h2>
        <p>Manage your account preferences.</p>
        <div className="account-modal-user">
          <div className="avatar avatar-blue">
            {(accountName || roleLabels[role]).split(/\s+/).slice(0, 2).map((part) => part[0]).join("").toUpperCase()}
          </div>
          <div>
            <strong>{accountName || "Account"}</strong>
            <small>{roleLabels[role]}</small>
          </div>
        </div>
        <button className="button secondary modal-wide" onClick={() => { onClose(); onLogout(); }}>Sign out</button>
      </div>
    </div>
  );
}

export default App;
