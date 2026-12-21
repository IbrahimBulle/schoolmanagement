from pathlib import Path

path = Path("schoolfrontend/src/App.jsx")
text = path.read_text(encoding="utf-8")
nl = "\r\n" if "\r\n" in text else "\n"


def replace(old, new):
    global text
    old = old.replace("\n", nl)
    new = new.replace("\n", nl)
    if old not in text:
        raise SystemExit("pattern not found: " + old[:60])
    text = text.replace(old, new, 1)


replace(
    'import { useEffect, useRef, useState } from "react";',
    'import { lazy, Suspense, useEffect, useRef, useState } from "react";',
)

replace(
    """import AdminWorkspace from "./AdminWorkspace";
import AdminSetupWizard from "./AdminSetupWizard";
import SuperAdminWorkspace from "./SuperAdminWorkspace";
import { TeacherDashboard as LiveTeacherDashboard, TeacherClasses as LiveTeacherClasses, TeacherStudents as LiveTeacherStudents, Gradebook as LiveGradebook } from "./TeacherWorkspace";
import { StudentDashboard, StudentResults, StudentPortalFees, StudentProfile } from "./StudentWorkspace";""",
    """// Workspaces load on demand so the login screen stays small and fast.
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
const StudentProfile = lazy(() => import("./StudentWorkspace").then((module) => ({ default: module.StudentProfile })));""",
)

replace(
    """        <div className="content">
          {adminNeedsSetup && (""",
    """        <div className="content">
          <Suspense fallback={<div className="admin-loading">Loading workspace...</div>}>
          {adminNeedsSetup && (""",
)

replace(
    """          {role === "superadmin" && <SuperAdminWorkspace page={page} onNotify={notify} onNavigate={setPage} />}
          <footer className="footer">""",
    """          {role === "superadmin" && <SuperAdminWorkspace page={page} onNotify={notify} onNavigate={setPage} />}
          </Suspense>
          <footer className="footer">""",
)

path.write_text(text, encoding="utf-8", newline="")
print("App.jsx patched")
