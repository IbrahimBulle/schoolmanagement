#!/usr/bin/env bash
# API smoke test for the multi-school ERP backend.
# Usage: BASE=http://127.0.0.1:18080 PSQL="psql" PGHOST=127.0.0.1 PGPORT=55432 PGUSER=postgres PGDATABASE=erp_legacy bash scripts/api_smoke_test.sh
set -u
BASE=${BASE:-http://127.0.0.1:18080}
PSQL=${PSQL:-psql}
export PGHOST=${PGHOST:-127.0.0.1}
export PGPORT=${PGPORT:-55432}
export PGUSER=${PGUSER:-postgres}
export PGDATABASE=${PGDATABASE:-erp_legacy}
WORK=$(cygpath -m "$(mktemp -d)" 2>/dev/null || mktemp -d)
BODY="$WORK/body.json"
FAIL=0
PASS=0

jget() {
  node -e 'let d="";process.stdin.on("data",c=>d+=c).on("end",()=>{try{const o=JSON.parse(d);let v=o;for(const k of process.argv[1].split(".")){if(k==="")continue;v=v[k]}console.log(v===undefined||v===null?"":v)}catch(e){console.log("")}})' "$1" < "$BODY"
}
jfind() {
  node -e 'let d="";process.stdin.on("data",c=>d+=c).on("end",()=>{try{const a=JSON.parse(d);const r=a.find(x=>String(x[process.argv[1]])===String(process.argv[2]));console.log(r?(r[process.argv[3]]??""):"")}catch(e){console.log("")}})' "$1" "$2" "$3" < "$BODY"
}
jlen() {
  node -e 'let d="";process.stdin.on("data",c=>d+=c).on("end",()=>{try{const o=JSON.parse(d);console.log(Array.isArray(o)?o.length:(o&&typeof o==="object"?Object.keys(o).length:0))}catch(e){console.log("-1")}})' < "$BODY"
}
ok() { PASS=$((PASS+1)); }
fail() { echo "FAIL: $*"; FAIL=$((FAIL+1)); }
check() { # label actual expected
  if [ "$2" = "$3" ]; then ok; else fail "$1: expected [$3] got [$2]"; fi
}
check_contains() { # label file text
  if grep -q "$3" "$2" 2>/dev/null; then ok; else fail "$1: [$3] not found in $2"; fi
}

call() { # method path jar [data] [expect=200]
  local method=$1 path=$2 jar=$3 data=${4-} expect=${5:-200}
  local token="" code=""
  if [ -f "$jar" ]; then token=$(grep -w csrf "$jar" 2>/dev/null | awk '{print $7}'); fi
  local hdr=()
  if [ -n "$token" ]; then hdr=(-H "X-CSRF-Token: $token"); fi
  if [ -n "$data" ]; then
    code=$(curl -s -o "$BODY" -w '%{http_code}' -b "$jar" -c "$jar" -X "$method" "${hdr[@]}" -H 'Content-Type: application/json' -d "$data" "$BASE$path")
  else
    code=$(curl -s -o "$BODY" -w '%{http_code}' -b "$jar" -c "$jar" -X "$method" "${hdr[@]}" "$BASE$path")
  fi
  if [ "$code" != "$expect" ]; then
    fail "$method $path expected $expect got $code body=$(head -c 300 "$BODY")"
  else ok; fi
}

rawcall() { # method path jar [data] -> echoes status, body in $BODY (no csrf header)
  local method=$1 path=$2 jar=$3 data=${4-}
  if [ -n "$data" ]; then
    curl -s -o "$BODY" -w '%{http_code}' -b "$jar" -c "$jar" -X "$method" -H 'Content-Type: application/json' -d "$data" "$BASE$path"
  else
    curl -s -o "$BODY" -w '%{http_code}' -b "$jar" -c "$jar" -X "$method" "$BASE$path"
  fi
}

login() { # jar data expect label
  local jar=$1 data=$2 expect=${3:-200} label=${4:-login}
  rm -f "$jar"
  local code
  code=$(curl -s -o "$BODY" -w '%{http_code}' -c "$jar" -H 'Content-Type: application/json' -d "$data" "$BASE/login")
  if [ "$code" != "$expect" ]; then fail "$label expected $expect got $code body=$(head -c 300 "$BODY")"; else ok; fi
}

sqlq() { "$PSQL" -w -t -A -c "$1" 2>/dev/null; }

# ---------- 1. Legacy Northstar data preserved ----------
printf '\n== Legacy data ==\n'
ADMIN="$WORK/admin.jar"
login "$ADMIN" '{"username":"0700000001","password":"Admin@1234","schoolCode":"northstar"}' 200 "legacy admin login"
check "legacy admin role" "$(jget role)" "admin"
call GET /session "$ADMIN"
check "session school code" "$(jget school.code)" "northstar"
call GET /students "$ADMIN"
check "legacy students count" "$(jlen)" "1"
check "legacy student name" "$(jget "0.studentName")" "Legacy Student"
LEGACY_STUDENT=$(jget "0.id")
call GET /classes "$ADMIN"
check "legacy class" "$(jget "0.Name")" "Grade 7"
LEGACY_CLASS=$(jget "0.ID")
call GET /units "$ADMIN"
check "legacy unit" "$(jget "0.Name")" "Mathematics"
call GET /terms "$ADMIN"
check "legacy term" "$(jget "0.Name")" "Term 1"

# ---------- 2. CSRF required on mutations ----------
printf '\n== CSRF ==\n'
ST=$(rawcall POST /classes "$ADMIN" '{"className":"NoCSRF"}')
check "mutation without CSRF token" "$ST" "403"

# ---------- 3. Admin cannot use superadmin API ----------
call GET /superadmin/overview "$ADMIN" "" 403
call POST /superadmin/plans "$ADMIN" '{"name":"Hack","price":"1"}' 403

# ---------- 4. Superadmin bootstrap and school creation ----------
printf '\n== Superadmin ==\n'
code=$(curl -s -o "$BODY" -w '%{http_code}' "$BASE/superadmin/bootstrap/status")
check "bootstrap status code" "$code" "200"
check "bootstrap available" "$(jget available)" "true"
code=$(curl -s -o "$BODY" -w '%{http_code}' -H 'Content-Type: application/json' -d '{"name":"Platform Owner","phoneNumber":"0799000000","password":"Super@1234"}' "$BASE/superadmin/bootstrap")
check "superadmin bootstrap" "$code" "201"
code=$(curl -s -o "$BODY" -w '%{http_code}' -H 'Content-Type: application/json' -d '{"name":"Again","phoneNumber":"0799000099","password":"Super@1234"}' "$BASE/superadmin/bootstrap")
check "second superadmin bootstrap blocked" "$code" "409"
SUPER="$WORK/super.jar"
login "$SUPER" '{"username":"0799000000","password":"Super@1234"}' 200 "superadmin login"
check "superadmin role" "$(jget role)" "superadmin"
call GET /superadmin/overview "$SUPER"
call GET /superadmin/plans "$SUPER"
PLAN_ID=$(jfind name Basic id)
check "seeded plan exists" "$([ -n "$PLAN_ID" ] && echo yes)" "yes"
call POST /superadmin/schools "$SUPER" "{\"name\":\"Green Valley Academy\",\"code\":\"greenvalley\",\"level\":\"Primary\",\"location\":\"Nairobi\",\"planId\":\"$PLAN_ID\",\"subscriptionStatus\":\"active\",\"adminName\":\"Grace Admin\",\"adminPhone\":\"0711000001\",\"adminPassword\":\"Admin2@1234\"}" 201
check "school2 create status" "$(jget code)" "greenvalley"
SCHOOL2=$(jget id)
ADMIN2_ID=$(jget admin.id)
call GET /superadmin/schools "$SUPER"
check "two schools listed" "$(jlen)" "2"
call POST /superadmin/schools "$SUPER" '{"name":"Duplicate","code":"greenvalley"}' 409

# ---------- 5. Onboarding ----------
printf '\n== School2 onboarding ==\n'
A2="$WORK/admin2.jar"
login "$A2" '{"username":"0711000001","password":"Admin2@1234","schoolCode":"greenvalley"}' 200 "school2 admin login"
check "school2 must change" "$(jget mustChangePassword)" "true"
call GET /students "$A2" "" 403
call PUT /me/password "$A2" '{"currentPassword":"Admin2@1234","newPassword":"Admin2@5678"}'
call GET /students "$A2"
check "school2 starts empty" "$(jlen)" "0"
call GET /classes "$A2"
check "school2 no classes" "$(jlen)" "0"
call POST /school/setup "$A2" '{"name":"Green Valley Academy","level":"Primary","location":"Nairobi","contact":"0711000001","terms":[{"name":"Term 1","startDate":"2026-01-05","endDate":"2026-12-01"}],"classes":["Grade 4","Grade 5"],"subjects":["English","Mathematics"]}'
check "setup classes created" "$(jget classesCreated)" "2"
check "setup subjects created" "$(jget subjectsCreated)" "2"
call GET /classes "$A2"
CLASS4=$(jfind Name "Grade 4" ID)
check "class4 exists" "$([ -n "$CLASS4" ] && echo yes)" "yes"
call GET /units "$A2"
MATH_UNIT=$(jfind Name "Mathematics" ID)
ENG_UNIT=$(jfind Name "English" ID)
call GET /terms "$A2"
TERM_ID=$(jget "0.ID")
call PUT "/terms/$TERM_ID" "$A2" '{"name":"Term 1","year":2026,"start_date":"2026-01-05","end_date":"2026-12-01","status":"active"}'
check "term activated" "$(jget Status)" "active"
call GET /school "$A2"
check "setup completed flag" "$(jget setupCompleted)" "true"
call POST /fee-templates "$A2" "{\"name\":\"Grade 4 Fees\",\"classId\":\"$CLASS4\",\"active\":true}"
TPL_ID=$(jget id)
call POST "/fee-templates/$TPL_ID/items" "$A2" '{"code":"TUITION","description":"Tuition","amount":"10000"}' 201
call POST /students "$A2" "{\"name\":\"Brian Pupil\",\"classId\":\"$CLASS4\",\"parentNumber\":\"0722000002\"}" 201
STUDENT2=$(jget ID)
ADM2=$(jget AdmissionNumber)
check "student2 default password" "$(jget defaultPassword)" "Welcome@2026"
check "student2 created" "$([ -n "$STUDENT2" ] && [ -n "$ADM2" ] && echo yes)" "yes"
call GET "/students/$STUDENT2/fees/summary" "$A2"
ACCT2=$(jget "0.ID")
check "invoice balance 10000" "$(jget "0.Balance")" "10000.00"

# ---------- 6. Cross-school isolation ----------
printf '\n== Cross-school isolation ==\n'
call GET "/students/$LEGACY_STUDENT" "$A2" "" 404
call PUT "/students/$LEGACY_STUDENT" "$A2" "{\"classId\":\"$CLASS4\",\"status\":\"active\"}" 404
call PUT "/classes/$LEGACY_CLASS" "$A2" '{"className":"Hacked"}' 404
call DELETE "/classes/$LEGACY_CLASS" "$A2" "" 404
call POST /students "$A2" "{\"name\":\"Wrong Class\",\"classId\":\"$LEGACY_CLASS\",\"parentNumber\":\"0700000002\"}" 400
call GET /superadmin/schools "$A2" "" 403
call GET /marks "$A2"
check "school2 sees no legacy marks" "$(jlen)" "0"

# ---------- 7. School fee payments ----------
printf '\n== School fees ==\n'
call POST /payments/admin "$A2" "{\"studentFeeAccountId\":\"$ACCT2\",\"amount\":\"4000\",\"method\":\"cash\",\"transactionReference\":\"CASH-001\"}" 201
check "cash payment status" "$(jget Status)" "completed"
call POST /payments/admin "$A2" "{\"studentFeeAccountId\":\"$ACCT2\",\"amount\":\"4000\",\"method\":\"cash\",\"transactionReference\":\"CASH-001\"}" 409
call POST /payments/admin "$A2" "{\"studentFeeAccountId\":\"$ACCT2\",\"amount\":\"-5\",\"method\":\"cash\"}" 400
call GET "/students/$STUDENT2/fees/summary" "$A2"
check "balance after payment" "$(jget "0.Balance")" "6000.00"
call GET /payments/recent "$A2"
check "recent payment listed" "$(jlen)" "1"

# ---------- 8. Student portal ----------
printf '\n== Student portal ==\n'
ST1="$WORK/student.jar"
login "$ST1" "{\"username\":\"$ADM2\",\"password\":\"Welcome@2026\",\"schoolCode\":\"greenvalley\"}" 200 "student login"
check "student must change" "$(jget mustChangePassword)" "true"
call PUT /me/password "$ST1" '{"currentPassword":"Welcome@2026","newPassword":"Pupil@1234"}'
call GET /portal/students "$ST1"
check "student portal self" "$(jget "0.relationship")" "self"
call GET "/portal/students/$STUDENT2/fees" "$ST1"
check "student sees balance" "$(jget "0.Balance")" "6000.00"
call GET "/portal/students/$STUDENT2/payments" "$ST1"
check "student sees payment" "$(jlen)" "1"
call GET "/portal/students/$LEGACY_STUDENT/fees" "$ST1" "" 404
call POST "/portal/students/$STUDENT2/payments" "$ST1" "{\"studentFeeAccountId\":\"$ACCT2\",\"amount\":\"100\",\"method\":\"cash\"}" 400
call GET /students "$ST1" "" 403
call GET /classes "$ST1" "" 403

# ---------- 9. Teacher and marks ----------
printf '\n== Teacher and marks ==\n'
call POST /teachers/register "$A2" '{"name":"Tom Teacher","phoneNumber":"0733000003","employeeNumber":"EMP-01"}' 201
TEACHER_ID=$(jget id)
TEACHER_USER=$(jget userId)
T1="$WORK/teacher.jar"
login "$T1" '{"username":"0733000003","password":"Welcome@2026","schoolCode":"greenvalley"}' 200 "teacher login"
call PUT /me/password "$T1" '{"currentPassword":"Welcome@2026","newPassword":"Teach@1234"}'
call GET /teachers/me/assignments "$T1"
check "teacher no assignments yet" "$(jlen)" "0"
call POST /teaching_assignments "$A2" "{\"teacherId\":\"$TEACHER_ID\",\"classId\":\"$CLASS4\",\"unitId\":\"$MATH_UNIT\"}" 201
call GET /teachers/me/assignments "$T1"
check "teacher sees assignment" "$(jlen)" "1"
call POST "/marks/$MATH_UNIT" "$T1" "{\"studentId\":\"$STUDENT2\",\"termId\":\"$TERM_ID\",\"score\":\"82\"}" 201
call POST "/marks/$ENG_UNIT" "$T1" "{\"studentId\":\"$STUDENT2\",\"termId\":\"$TERM_ID\",\"score\":\"70\"}" 403
call GET "/portal/students/$STUDENT2/results?termid=$TERM_ID" "$ST1"
check "pending mark hidden from student" "$(jlen)" "0"
call GET /marks "$A2"
check "admin sees pending mark" "$(jlen)" "1"
MARK_ID=$(jget "0.id")
call PUT "/marks/$MARK_ID/status" "$A2" '{"status":"approved"}'
call GET "/portal/students/$STUDENT2/results?termid=$TERM_ID" "$ST1"
check "approved mark visible" "$(jlen)" "1"
check "CBC grade computed" "$(jget "0.gradeCode")" "EE2"
call GET "/portal/students/$STUDENT2/results/pdf?termid=$TERM_ID&year=2026" "$ST1"
call GET /students "$T1" "" 403
call PUT "/marks/$MARK_ID/status" "$T1" '{"status":"approved"}' 403

# ---------- 10. Merged parent (guardian) portal ----------
printf '\n== Parent portal (merged with student) ==\n'
call POST /students "$A2" "{\"name\":\"Second Child\",\"classId\":\"$CLASS4\",\"parentNumber\":\"0722000002\"}" 201
STUDENT3=$(jget ID)
call POST /guardians "$A2" "{\"name\":\"Mary Parent\",\"phoneNumber\":\"0744000004\",\"studentIds\":[\"$STUDENT2\"]}" 201
check "guardian default password" "$(jget defaultPassword)" "Welcome@2026"
G1="$WORK/parent.jar"
login "$G1" '{"username":"0744000004","password":"Welcome@2026","schoolCode":"greenvalley"}' 200 "parent login"
check "parent uses student role" "$(jget role)" "student"
call PUT /me/password "$G1" '{"currentPassword":"Welcome@2026","newPassword":"Parent@1234"}'
call GET /portal/students "$G1"
check "parent sees linked child" "$(jlen)" "1"
check "child relationship" "$(jget "0.relationship")" "child"
check "child name" "$(jget "0.name")" "Brian Pupil"
call GET "/portal/students/$STUDENT2/results?termid=$TERM_ID" "$G1"
check "parent sees child result" "$(jlen)" "1"
call GET "/portal/students/$STUDENT2/fees" "$G1"
check "parent sees child fees" "$(jlen)" "1"
call GET "/portal/students/$STUDENT2/payments" "$G1"
check "parent sees payment history" "$(jlen)" "1"
call GET "/portal/students/$STUDENT3/fees" "$G1" "" 404
call GET "/portal/students/$LEGACY_STUDENT/fees" "$G1" "" 404
call GET /guardians "$A2"
check "admin lists guardian" "$(jlen)" "1"
call PUT "/guardians/$(jget "0.id")/students" "$A2" "{\"studentIds\":[\"$STUDENT2\",\"$STUDENT3\"]}"
call GET /portal/students "$G1"
check "parent now sees two children" "$(jlen)" "2"

# ---------- 11. Admin user management ----------
printf '\n== User management ==\n'
call GET "/users?role=teacher" "$A2"
check "teacher user listed" "$(jlen)" "1"
call PUT "/users/$TEACHER_USER/status" "$A2" '{"active":false}'
call GET /teachers/me/assignments "$T1" "" 403
call PUT "/users/$TEACHER_USER/status" "$A2" '{"active":true}'
call GET /teachers/me/assignments "$T1"
check "teacher re-enabled" "$(jlen)" "1"

# ---------- 12. Suspension blocks the school ----------
printf '\n== School suspension ==\n'
call POST "/superadmin/schools/$SCHOOL2/status" "$SUPER" '{"status":"suspended"}'
call GET /students "$A2" "" 403
call GET /portal/students "$ST1" "" 403
login "$WORK/suspended.jar" '{"username":"0711000001","password":"Admin2@5678","schoolCode":"greenvalley"}' 403 "suspended login blocked"
call POST "/superadmin/schools/$SCHOOL2/status" "$SUPER" '{"status":"active"}'
call GET /students "$A2"
check "school restored after reactivation" "$(jlen)" "2"

# ---------- 13. Superadmin admin & plan management ----------
printf '\n== Superadmin management ==\n'
call GET /superadmin/admins "$SUPER"
check "admins listed" "$(jlen)" "2"
call POST "/superadmin/schools/$SCHOOL2/admin" "$SUPER" '{"name":"Second Admin","phoneNumber":"0711000002"}' 201
ADMIN3_ID=$(jget id)
call PUT "/superadmin/admins/$ADMIN3_ID/status" "$SUPER" '{"active":false}'
call POST "/superadmin/admins/$ADMIN3_ID/password/reset" "$SUPER"
check "admin password reset returns default" "$([ -n "$(jget defaultPassword)" ] && echo yes)" "yes"
call PUT "/superadmin/admins/$ADMIN2_ID/status" "$SUPER" '{"active":false}'
call GET /students "$A2" "" 403
call PUT "/superadmin/admins/$ADMIN2_ID/status" "$SUPER" '{"active":true}'
call GET /students "$A2"
call POST /superadmin/plans "$SUPER" '{"name":"Weekend Plan","description":"Test","price":"9999.50","billingCycle":"yearly"}'
PLAN2=$(jget id)
call PUT "/superadmin/plans/$PLAN2" "$SUPER" '{"name":"Weekend Plan","description":"Updated","price":"8999.50","billingCycle":"yearly"}'
call DELETE "/superadmin/plans/$PLAN2" "$SUPER" "" 204

# ---------- 14. Platform billing (separate from school fees) ----------
printf '\n== Platform subscriptions ==\n'
call POST /superadmin/invoices "$SUPER" "{\"schoolId\":\"$SCHOOL2\",\"description\":\"December subscription\",\"amount\":\"12000\",\"dueDate\":\"2026-12-31\"}" 201
INV_ID=$(jget id)
call GET "/superadmin/invoices?schoolId=$SCHOOL2" "$SUPER"
check "invoice balance 12000" "$(jfind id "$INV_ID" balance)" "12000.00"
call POST /superadmin/payments "$SUPER" "{\"schoolId\":\"$SCHOOL2\",\"invoiceId\":\"$INV_ID\",\"amount\":\"5000\",\"method\":\"bank\",\"reference\":\"BANK-001\"}" 201
call GET "/superadmin/invoices?schoolId=$SCHOOL2" "$SUPER"
check "invoice balance after partial" "$(jfind id "$INV_ID" balance)" "7000.00"
check "invoice still pending" "$(jfind id "$INV_ID" status)" "pending"
call POST /superadmin/payments "$SUPER" "{\"schoolId\":\"$SCHOOL2\",\"invoiceId\":\"$INV_ID\",\"amount\":\"5000\",\"method\":\"bank\",\"reference\":\"BANK-001\"}" 409
call POST /superadmin/payments "$SUPER" "{\"schoolId\":\"$SCHOOL2\",\"invoiceId\":\"$INV_ID\",\"amount\":\"7000\",\"method\":\"bank\",\"reference\":\"BANK-002\"}" 201
call GET "/superadmin/invoices?schoolId=$SCHOOL2" "$SUPER"
check "invoice paid" "$(jfind id "$INV_ID" status)" "paid"
check "invoice balance zero" "$(jfind id "$INV_ID" balance)" "0.00"
call GET /superadmin/payments "$SUPER"
check "two platform payments" "$(jlen)" "2"
call GET /superadmin/revenue "$SUPER"
check "revenue total" "$(jget totalRevenue)" "12000.00"
call GET /superadmin/payments "$A2" "" 403
call GET "/students/$STUDENT2/fees/summary" "$A2"
check "school fee balance unaffected by platform payment" "$(jget "0.Balance")" "6000.00"

# ---------- 15. School backup + restore ----------
printf '\n== School backup and restore ==\n'
call POST /superadmin/backups "$SUPER" "{\"scope\":\"school\",\"schoolId\":\"$SCHOOL2\"}" 201
BACKUP_SCHOOL=$(jget id)
check "school backup completed" "$(jget status)" "completed"
code=$(curl -s -b "$SUPER" -o "$WORK/school-backup.json" -w '%{http_code}' "$BASE/superadmin/backups/$BACKUP_SCHOOL/download")
check "school backup download" "$code" "200"
check_contains "school backup content" "$WORK/school-backup.json" "school-erp-backup"
sqlq "UPDATE classes SET name='TAMPERED CLASS' WHERE school_id='$SCHOOL2' AND name='Grade 4'; UPDATE users SET name='TAMPERED NAME' WHERE school_id='$SCHOOL2' AND name='Brian Pupil';" >/dev/null
call GET /classes "$A2"
check "tamper applied" "$([ -n "$(jfind Name "TAMPERED CLASS" ID)" ] && echo yes)" "yes"
call POST "/superadmin/backups/$BACKUP_SCHOOL/restore" "$SUPER"
call GET /classes "$A2"
check "class restored" "$([ -n "$(jfind Name "Grade 4" ID)" ] && echo yes)" "yes"
call GET /students "$A2"
check "student name restored" "$(jfind id "$STUDENT2" studentName)" "Brian Pupil"
call GET /students "$ADMIN"
check "northstar data untouched by school restore" "$(jlen)" "1"

# ---------- 16. School admin backup + restore ----------
printf '\n== Admin backup and restore ==\n'
code=$(curl -s -b "$A2" -o "$WORK/admin-backup.json" -w '%{http_code}' "$BASE/admin/backup")
check "admin backup download" "$code" "200"
TOKEN=$(grep -w csrf "$A2" | awk '{print $7}')
sqlq "UPDATE classes SET name='ADMIN TAMPER' WHERE school_id='$SCHOOL2' AND name='Grade 4';" >/dev/null
code=$(curl -s -o "$BODY" -w '%{http_code}' -b "$A2" -X POST -H "X-CSRF-Token: $TOKEN" -H 'Content-Type: application/json' --data-binary @"$WORK/admin-backup.json" "$BASE/admin/backup/restore")
check "admin restore status" "$code" "200"
call GET /classes "$A2"
check "admin restore fixed class" "$([ -n "$(jfind Name "Grade 4" ID)" ] && echo yes)" "yes"

# ---------- 17. Platform backup + restore ----------
printf '\n== Platform backup and restore ==\n'
call POST /superadmin/backups "$SUPER" '{"scope":"platform"}' 201
BACKUP_PLATFORM=$(jget id)
check "platform backup completed" "$(jget status)" "completed"
code=$(curl -s -b "$SUPER" -o "$WORK/platform.dump" -w '%{http_code}' "$BASE/superadmin/backups/$BACKUP_PLATFORM/download")
check "platform backup download" "$code" "200"
if [ -s "$WORK/platform.dump" ]; then ok; else fail "platform dump empty"; fi
check_contains "platform dump is custom format" "$WORK/platform.dump" "PGDMP"
sqlq "UPDATE classes SET name='PLATFORM TAMPER' WHERE name='Grade 4'; UPDATE users SET name='PLATFORM TAMPER' WHERE name='Legacy Student';" >/dev/null
call POST "/superadmin/backups/$BACKUP_PLATFORM/restore" "$SUPER"
sleep 1
call GET /students "$ADMIN"
check "platform restore fixed northstar" "$(jget "0.studentName")" "Legacy Student"
call GET /classes "$A2"
check "platform restore fixed school2" "$([ -n "$(jfind Name "Grade 4" ID)" ] && echo yes)" "yes"
call GET /superadmin/activity "$SUPER"
check "audit log has entries" "$([ "$(jlen)" -gt 5 ] && echo yes)" "yes"

# ---------- 18. Login rate limiting ----------
printf '\n== Rate limiting ==\n'
RL=0
for i in $(seq 1 11); do
  code=$(curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d '{"username":"0700000001","password":"WrongPass@1","schoolCode":"northstar"}' "$BASE/login")
  if [ "$code" = "429" ]; then RL=1; break; fi
done
check "login rate limited after repeated failures" "$RL" "1"

# ---------- 19. Old bootstrap endpoints removed / health ----------
code=$(curl -s -o /dev/null -w '%{http_code}' "$BASE/health")
check "health endpoint" "$code" "200"
HDR=$(curl -s -I "$BASE/health" | tr -d '\r')
echo "$HDR" | grep -qi "X-Content-Type-Options: nosniff" && ok || fail "security header missing"

echo
echo "PASS=$PASS FAIL=$FAIL"
rm -rf "$WORK"
[ "$FAIL" -eq 0 ]
