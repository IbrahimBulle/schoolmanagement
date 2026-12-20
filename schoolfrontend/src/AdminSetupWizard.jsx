import { useEffect, useState } from "react";
import { FiPlus, FiTrash2 } from "react-icons/fi";
import { apiGet, apiPost } from "./api";

const emptySchool = { name: "", level: "", location: "", contact: "", logo: "" };

// Guided onboarding for a newly created school: profile, terms, classes and subjects.
export default function AdminSetupWizard({ onNotify, onDone, onLogout }) {
  const [school, setSchool] = useState(emptySchool);
  const [terms, setTerms] = useState([
    { name: "Term 1", startDate: "", endDate: "" },
    { name: "Term 2", startDate: "", endDate: "" },
    { name: "Term 3", startDate: "", endDate: "" },
  ]);
  const [classes, setClasses] = useState("");
  const [subjects, setSubjects] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    apiGet("/school")
      .then((data) => {
        if (!alive || !data) return;
        setSchool({
          name: data.name || "",
          level: data.level || "",
          location: data.location || "",
          contact: data.contact || "",
          logo: data.logo || "",
        });
      })
      .catch((err) => alive && setError(err.message || "Could not load school profile."))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, []);

  function updateTerm(index, field, value) {
    setTerms((current) => current.map((term, i) => (i === index ? { ...term, [field]: value } : term)));
  }

  async function chooseLogo(event) {
    const file = event.target.files?.[0];
    if (!file) return;
    if (!file.type.startsWith("image/")) {
      setError("Choose an image file for the school logo.");
      return;
    }
    if (file.size > 1024 * 1024) {
      setError("The logo must be 1 MB or smaller.");
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      setSchool((current) => ({ ...current, logo: String(reader.result) }));
      setError("");
    };
    reader.readAsDataURL(file);
  }

  async function submit(event) {
    event.preventDefault();
    setError("");
    if (!school.name.trim()) {
      setError("School name is required.");
      return;
    }
    setSaving(true);
    try {
      const validTerms = terms.filter((term) => term.name.trim() && term.startDate && term.endDate);
      const result = await apiPost("/school/setup", {
        ...school,
        name: school.name.trim(),
        level: school.level.trim(),
        location: school.location.trim(),
        contact: school.contact.trim(),
        terms: validTerms,
        classes: classes.split(/[\n,]/).map((value) => value.trim()).filter(Boolean),
        subjects: subjects.split(/[\n,]/).map((value) => value.trim()).filter(Boolean),
      });
      onNotify(result?.message || "School setup complete");
      await onDone();
    } catch (err) {
      setError(err.message || "Could not finish school setup.");
    } finally {
      setSaving(false);
    }
  }

  if (loading) return <div className="admin-loading">Loading school setup...</div>;

  return (
    <div className="setup-shell">
      <div className="page-heading">
        <div>
          <div className="eyebrow">GETTING STARTED</div>
          <h1>Set up your school</h1>
          <p>Complete your school profile, academic terms, classes and subjects. You can edit these later in School settings.</p>
        </div>
        <div className="heading-actions">
          <button className="button secondary" type="button" onClick={onLogout}>Sign out</button>
        </div>
      </div>
      {error && <div className="admin-notice error">{error}<button onClick={() => setError("")}>Dismiss</button></div>}
      <form className="setup-grid" onSubmit={submit}>
        <section className="panel">
          <div className="panel-title"><div><h3>1. School profile</h3><p>Name and details shown on reports and the portal.</p></div></div>
          <div className="form-grid">
            <label className="admin-field">School name *
              <input name="setupSchoolName" value={school.name} onChange={(event) => setSchool({ ...school, name: event.target.value })} required maxLength={120} />
            </label>
            <label className="admin-field">Level or type
              <input name="setupSchoolLevel" value={school.level} onChange={(event) => setSchool({ ...school, level: event.target.value })} placeholder="e.g. Primary & Junior" maxLength={80} />
            </label>
            <label className="admin-field">Location
              <input name="setupSchoolLocation" value={school.location} onChange={(event) => setSchool({ ...school, location: event.target.value })} placeholder="Town or county" maxLength={100} />
            </label>
            <label className="admin-field">Contact
              <input name="setupSchoolContact" value={school.contact} onChange={(event) => setSchool({ ...school, contact: event.target.value })} placeholder="Phone or email" maxLength={100} />
            </label>
            <label className="admin-field">School logo (optional)
              <input type="file" accept="image/*" onChange={chooseLogo} />
            </label>
          </div>
          {school.logo && (
            <div className="setup-logo-row">
              <img src={school.logo} alt="School logo preview" />
              <button type="button" className="button secondary small" onClick={() => setSchool({ ...school, logo: "" })}>Remove logo</button>
            </div>
          )}
        </section>

        <section className="panel">
          <div className="panel-title"><div><h3>2. Academic terms</h3><p>Add the terms for the year. Dates are required for each term you keep.</p></div></div>
          <div className="setup-terms">
            {terms.map((term, index) => (
              <div className="setup-term-row" key={term.name || index}>
                <label className="admin-field">Term name
                  <input name={`termName${index}`} value={term.name} onChange={(event) => updateTerm(index, "name", event.target.value)} placeholder="Term 1" />
                </label>
                <label className="admin-field">Start date
                  <input name={`termStart${index}`} type="date" value={term.startDate} onChange={(event) => updateTerm(index, "startDate", event.target.value)} />
                </label>
                <label className="admin-field">End date
                  <input name={`termEnd${index}`} type="date" value={term.endDate} onChange={(event) => updateTerm(index, "endDate", event.target.value)} />
                </label>
                <button type="button" className="icon-button" aria-label="Remove term" onClick={() => setTerms(terms.filter((_, i) => i !== index))}><FiTrash2 /></button>
              </div>
            ))}
          </div>
          <button type="button" className="button secondary small" onClick={() => setTerms([...terms, { name: "", startDate: "", endDate: "" }])}><FiPlus /> Add term</button>
        </section>

        <section className="panel">
          <div className="panel-title"><div><h3>3. Classes</h3><p>One class per line or separated by commas, e.g. Grade 1, Grade 2.</p></div></div>
          <label className="admin-field">
            <textarea name="setupClasses" className="form-input setup-textarea" rows={5} value={classes} onChange={(event) => setClasses(event.target.value)} placeholder="Grade 1&#10;Grade 2&#10;Grade 3" />
          </label>
        </section>

        <section className="panel">
          <div className="panel-title"><div><h3>4. Subjects</h3><p>One subject per line or separated by commas, e.g. Mathematics, English.</p></div></div>
          <label className="admin-field">
            <textarea name="setupSubjects" className="form-input setup-textarea" rows={5} value={subjects} onChange={(event) => setSubjects(event.target.value)} placeholder="Mathematics&#10;English&#10;Science" />
          </label>
        </section>

        <div className="setup-actions">
          <button className="button primary" type="submit" disabled={saving}>{saving ? "Saving school setup..." : "Finish setup"}</button>
        </div>
      </form>
    </div>
  );
}
