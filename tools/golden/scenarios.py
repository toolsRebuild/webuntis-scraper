"""Invented WebUntis data for the golden captures.

Everything here is made up. The data is written to go/testdata/fake/ so the
Go tests serve exactly the same responses.
"""
from __future__ import annotations

import copy
from datetime import date, timedelta

PERSON = 4242
CLASS = "4AHIF"
USER = "erika"
PASSWORD = "s3cret"
MOBILE_KEY = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"     # RFC 6238 test secret

UNITS = [(750, 840), (845, 935), (940, 1030), (1045, 1135), (1140, 1230),
         (1235, 1325), (1330, 1420), (1420, 1510), (1510, 1600)]

SUBJECTS = {"MATH": "Mathematics", "ENG": "English", "GEO": "Geography",
            "PROG": "Programming", "NET": "Networks", "D": "German", "ETH": "Ethics",
            "PE": "Physical Education", "SYP": "System Planning", "GGP": "History",
            "LAB": "Laboratory"}
TEACHERS = {"TCH1": "Anna Alpha", "TCH2": "Bernd Beta", "TCH3": "Clara Gamma",
            "TCH4": "Dora Delta", "TCH5": "Emil Epsilon", "TCH6": "Fritz Zeta",
            "TCH7": "Gina Eta", "TCH8": "Hans Theta", "TCH9": "Ida Iota"}
ROOMS = {"R101": "Room 101", "R102": "Room 102", "R201": "Lab 201", "R202": "Lab 202",
         "R205": "Room 205", "R301": "Room 301", "GYM": "Gymnasium"}

# weekday -> [(period index, subject, teacher, room)]
WEEK = {
    0: [(0, "MATH", "TCH1", "R101"), (1, "MATH", "TCH1", "R101"), (2, "ENG", "TCH3", "R102"),
        (3, "GEO", "TCH2", "R101"), (4, "PROG", "TCH6", "R201"), (4, "NET", "TCH7", "R202"),
        (5, "PROG", "TCH6", "R201"), (5, "NET", "TCH7", "R202")],
    1: [(0, "D", "TCH5", "R101"), (1, "ENG", "TCH3", "R102"), (2, "MATH", "TCH1", "R101"),
        (3, "ETH", "TCH5", "R102"), (5, "PE", "TCH8", "GYM"), (6, "PE", "TCH8", "GYM")],
    2: [(0, "SYP", "TCH6", "R205"), (1, "SYP", "TCH6", "R205"), (2, "SYP", "TCH6", "R205"),
        (3, "MATH", "TCH1", "R101"), (7, "PROG", "TCH6", "R201"), (8, "PROG", "TCH6", "R201")],
    3: [(0, "NET", "TCH7", "R202"), (1, "NET", "TCH7", "R202"), (2, "D", "TCH5", "R101"),
        (3, "GEO", "TCH2", "R101")],
    4: [(0, "MATH", "TCH1", "R101"), (1, "ENG", "TCH3", "R102"), (2, "GGP", "TCH2", "R101")],
}

FIRST_DAY = date(2026, 9, 14)
LAST_DAY = date(2026, 12, 23)
HOLIDAYS = [
    {"id": 1, "name": "Herbst", "longName": "Herbstferien",
     "start": "2026-10-27T00:00:00", "end": "2026-10-31T23:59:59"},
    {"id": 2, "name": "NF", "longName": "Nationalfeiertag",
     "start": "2026-10-26T00:00:00", "end": "2026-10-26T23:59:59"},
    {"id": 3, "name": "AS", "longName": "Allerseelen",
     "start": "2026-11-02T00:00:00", "end": "2026-11-02T23:59:59"},
    {"id": 4, "name": "MH", "longName": "Maria Empfängnis",
     "start": "2026-12-08", "end": "2026-12-08"},
    {"id": 5, "name": "WF", "longName": "Weihnachtsferien",
     "start": "2026-12-24", "end": "2027-01-06"},
    {"id": 6, "name": "Old", "longName": "Sommerferien 2026",
     "start": "2026-07-04", "end": "2026-09-06"},
    {"id": 7, "name": "Broken", "start": "", "end": "2026-05-01"},
    {"id": 8, "name": "SF", "longName": "",
     "start": "2027-02-15", "end": "2027-02-08"},
]


def _hm(t: int) -> str:
    return f"{t // 100:02d}:{t % 100:02d}"


def _el(kind: str, short: str, status: str = "REGULAR") -> dict:
    names = {"SUBJECT": SUBJECTS, "TEACHER": TEACHERS, "ROOM": ROOMS}.get(kind, {})
    out = {"type": kind, "shortName": short, "longName": names.get(short, short),
           "displayName": names.get(short, short), "status": status}
    return out


def _entry(day: date, period: int, subject: str | None, teacher: str | None,
           room: str | None, end_period: int | None = None, **extra) -> dict:
    start, _ = UNITS[period]
    _, end = UNITS[end_period if end_period is not None else period]
    iso = day.isoformat()
    entry = {
        "ids": [int(day.strftime("%m%d")) * 100 + period],
        "duration": {"start": f"{iso}T{_hm(start)}", "end": f"{iso}T{_hm(end)}"},
        "type": "NORMAL_TEACHING_PERIOD",
        "status": "REGULAR",
        "lessonText": "",
        "lessonInfo": "",
        "substitutionText": "",
        "notesAll": "",
        "position1": [{"current": _el("TEACHER", teacher)}] if teacher else [],
        "position2": [{"current": _el("SUBJECT", subject)}] if subject else [],
        "position3": [{"current": _el("ROOM", room)}] if room else [],
        "position4": [{"current": _el("CLASS", CLASS)}],
    }
    entry.update(extra)
    return entry


def _school_days():
    off = set()
    for h in HOLIDAYS[:5]:
        s, e = date.fromisoformat(h["start"][:10]), date.fromisoformat(h["end"][:10])
        while s <= e:
            off.add(s)
            s += timedelta(days=1)
    d = FIRST_DAY
    while d <= LAST_DAY:
        if d.weekday() < 5 and d not in off:
            yield d
        d += timedelta(days=1)


def _special(day: date, entries: list[dict]) -> list[dict]:
    iso = day.isoformat()
    if iso == "2026-10-05":
        entries[2]["substitutionText"] = "Raumtausch mit 3BHIF"
        entries[3]["lessonText"] = "Kartenkunde"
    if iso == "2026-10-06":                                  # today
        entries[1]["status"] = "CANCELLED"                   # ENG cancelled
        entries[2]["status"] = "CHANGED"                     # MATH: substitute teacher
        entries[2]["position1"] = [{"current": _el("TEACHER", "TCH9", "ADDED"),
                                    "removed": _el("TEACHER", "TCH1", "REMOVED")}]
        entries[3]["position4"] = [{"current": _el("CLASS", CLASS, "REMOVED")},
                                   {"current": _el("CLASS", "4BHIF")}]
    if iso == "2026-10-07":
        for e in entries[:3]:                                # SYP: new room
            e["status"] = "CHANGED"
            e["position3"] = [{"current": _el("ROOM", "R301", "ADDED"),
                               "removed": _el("ROOM", "R205", "REMOVED")}]
        entries[3]["status"] = "EXAM"
        entries[3]["type"] = "EXAM"
        entries[3]["lessonInfo"] = "Schularbeit"
    if iso == "2026-10-08":                                  # hiking day
        for e in entries:
            e["status"] = "CANCELLED"
        entries.append(_entry(day, 0, None, "TCH2", None, end_period=5, type="EVENT",
                              status="REGULAR", lessonInfo="Wandertag",
                              position3=[]))
        entries[-1]["position1"].append({"current": _el("TEACHER", "TCH5")})
    if iso == "2026-10-09":
        entries[2]["position1"] = [{"removed": _el("TEACHER", "TCH2", "REMOVED")}]
        entries.append(_entry(day, 3, "LAB", "TCH4", "R201", status="ADDITIONAL",
                              notesAll="bring safety glasses"))
    if iso == "2026-10-12":                                  # all cancelled
        for e in entries:
            e["status"] = "CANCEL"
    if iso == "2026-10-13":
        entries[0]["substitutionText"] = "Vertretung durch TCH4"
        entries[0]["status"] = "SUBSTITUTION"
        entries[0]["position1"] = [{"current": _el("TEACHER", "TCH4", "ADDED"),
                                    "removed": _el("TEACHER", "TCH5", "REMOVED")}]
    return entries


def grid_days() -> list[dict]:
    days = []
    for d in _school_days():
        entries = [_entry(d, p, s, t, r) for p, s, t, r in WEEK[d.weekday()]]
        days.append({"date": d.isoformat(), "resourceType": "STUDENT", "status": "REGULAR",
                     "dayEntries": [], "gridEntries": _special(d, entries), "backEntries": []})
    return days


def rpc_lessons() -> list[dict]:
    out = []
    n = 0
    for d in _school_days():
        for p, s, t, r in WEEK[d.weekday()]:
            n += 1
            start, end = UNITS[p]
            lesson = {"id": n, "date": int(d.strftime("%Y%m%d")), "startTime": start,
                      "endTime": end, "kl": [{"id": 1, "name": CLASS, "longname": CLASS}],
                      "te": [{"id": 9, "name": t, "longname": TEACHERS[t]}],
                      "su": [{"id": 3, "name": s, "longname": SUBJECTS[s]}],
                      "ro": [{"id": 5, "name": r, "longname": ROOMS[r]}],
                      "activityType": "Unterricht"}
            if d.isoformat() == "2026-10-06" and p == 1:
                lesson["code"] = "cancelled"
            if d.isoformat() == "2026-10-06" and p == 2:
                lesson["code"] = "irregular"
                lesson["substText"] = "Vertretung"
            if d.isoformat() == "2026-10-07" and p == 3:
                lesson["lstype"] = "ex"
                lesson["lstext"] = "Schularbeit"
            out.append(lesson)
    return out


def app_data(person=None, students=None) -> dict:
    user = {"person": person if person is not None
            else {"id": PERSON, "displayName": "Erika Beispiel"}}
    if students is not None:
        user["students"] = students
    return {
        "user": user,
        "currentSchoolYear": {
            "id": 12, "name": "2026/2027",
            "dateRange": {"start": "2026-09-07", "end": "2027-07-02"},
            "timeGrid": {"units": [{"unitOfDay": i + 1, "startTime": s, "endTime": e}
                                   for i, (s, e) in reversed(list(enumerate(UNITS)))]},
        },
        "holidays": HOLIDAYS,
        "isPlayground": False,
    }


EXAMS = [
    {"id": 1, "examType": "TEST", "name": "Test 1", "examDate": 20260930, "startTime": 940,
     "endTime": 1030, "subject": "MATH", "teachers": ["TCH1"], "rooms": ["R101"],
     "studentClass": [CLASS], "text": "Kapitel 1-2", "grade": "2"},
    {"id": 2, "examType": "SA", "name": "Schularbeit 1", "examDate": 20261007,
     "startTime": 1045, "endTime": 1135, "subject": "MATH", "teachers": ["TCH1"],
     "rooms": ["R101"], "studentClass": [CLASS], "text": "", "grade": ""},
    {"id": 3, "examType": "TEST", "name": "Vocabulary test", "examDate": 20261015,
     "startTime": 845, "endTime": 935, "subject": "ENG", "teachers": ["TCH3"],
     "rooms": ["R102"], "studentClass": [CLASS], "text": "Unit 3", "grade": ""},
    {"id": 4, "examType": "PRES", "name": "", "examDate": 20261120, "startTime": 0,
     "endTime": 0, "subject": "PROG", "teachers": ["TCH6", "TCH7"], "rooms": [],
     "studentClass": [CLASS], "text": "", "grade": ""},
    {"id": 5, "examType": "SA", "name": "Schularbeit 2 – Grammatik", "examDate": 20270310,
     "startTime": 750, "endTime": 935, "subject": "D", "teachers": ["TCH5"],
     "rooms": ["R101", "R102"], "studentClass": [CLASS], "text": "", "grade": ""},
]

HOMEWORK = {
    "records": [{"homeworkId": 1, "teacherId": 3, "elementIds": [7]},
                {"homeworkId": 2, "teacherId": 1}, {"homeworkId": 3, "teacherId": 6},
                {"homeworkId": 4, "teacherId": 3}, {"homeworkId": 5, "teacherId": 5},
                {"homeworkId": 6, "teacherId": 1}],
    "homeworks": [
        {"id": 1, "lessonId": 10, "date": 20260929, "dueDate": 20261006,
         "text": "Read chapter 3 of the novel and write a summary of about two hundred "
                 "words; focus on the well-known turning-point and the narrator's role.\n\n"
                 "Bring the book!",
         "remark": "  see   moodle ", "completed": False,
         "attachments": [{"id": 9, "name": "worksheet.pdf"}]},
        {"id": 2, "lessonId": 11, "date": 20260928, "dueDate": 20261001,
         "text": "Exercises 4.1–4.7", "remark": "", "completed": False, "attachments": []},
        {"id": 3, "lessonId": 12, "date": 20260930, "dueDate": 20261014,
         "text": "Implement the linked list (push, pop, peek) in C — with tests.",
         "remark": "", "completed": True, "attachments": []},
        {"id": 4, "lessonId": 10, "date": 20261005, "dueDate": 20261012,
         "text": "Vokabeln Unit 4 lernen 😀", "remark": "", "completed": False,
         "attachments": [{"id": 1}, {"id": 2}]},
        {"id": 5, "lessonId": 13, "date": 20261006, "dueDate": 20261007,
         "text": "   ", "remark": "Erörterung: Einleitung", "completed": False,
         "attachments": []},
        {"id": 6, "lessonId": 11, "date": 20260601, "dueDate": 20260610,
         "text": "Old homework from last year", "remark": "", "completed": False,
         "attachments": []},
    ],
    "lessons": [{"id": 10, "subject": "ENG", "lessonType": "Unterricht"},
                {"id": 11, "subject": "MATH", "lessonType": "Unterricht"},
                {"id": 12, "subject": "PROG", "lessonType": "Unterricht"},
                {"id": 13, "subject": "D", "lessonType": "Unterricht"}],
    "teachers": [{"id": 1, "name": "TCH1"}, {"id": 3, "name": "TCH3"},
                 {"id": 5, "name": "TCH5"}, {"id": 6, "name": "TCH6"}],
}

ABSENCES = {
    "absences": [
        {"id": 1, "startDate": 20260915, "endDate": 20260915, "startTime": 800,
         "endTime": 1240, "createDate": 1757923200000, "lastUpdate": 1757923200000,
         "createdUser": "TCH1", "reasonId": 2, "reason": "", "text": "Arzttermin",
         "interruptions": [], "studentName": "Beispiel Erika", "excuseStatus": None,
         "isExcused": True, "excuse": {"id": 3, "text": "note from parents",
                                       "excuseDate": 20260916, "excuseStatus": "entsch."}},
        {"id": 2, "startDate": 20260925, "endDate": 20260929, "startTime": 1045,
         "endTime": 935, "createDate": 1758790800000, "createdUser": "TCH2",
         "reasonId": 3, "reason": "Krankheit", "text": "Grippe, mehrere Tage zu Hause "
         "geblieben und dann noch einen Tag länger wegen Fieber.", "isExcused": False,
         "excuseStatus": "offen", "excuse": None},
        {"id": 3, "startDate": 20261002, "endDate": 20261002, "startTime": 1330,
         "endTime": 1510, "createDate": 0, "createdUser": None, "reasonId": 99,
         "reason": "", "text": "", "isExcused": False, "excuseStatus": "", "excuse": {}},
        {"id": 4, "startDate": 20261006, "endDate": 20261006, "startTime": 940,
         "endTime": 1030, "createDate": 1791273000000, "createdUser": "TCH9",
         "reasonId": 2, "reason": "", "text": "", "isExcused": True, "excuseStatus": None,
         "excuse": {"text": ""}},
    ],
    "absenceReasons": [{"id": 2, "name": "Arzt", "longName": "Arztbesuch"},
                       {"id": 3, "name": "Krank"}, "junk"],
}

MESSAGES = [
    {"id": 101, "subject": "Elternabend", "contentPreview": "Am Donnerstag …",
     "sender": {"displayName": "Direktion", "id": 1}, "sentDateTime": "2026-10-01T08:00",
     "isMessageRead": False, "hasAttachments": True},
    {"id": 102, "subject": "Schikurs", "contentPreview": "Anmeldung bis Freitag",
     "sender": {"name": "TCH8"}, "sentDateTime": "2026-09-20T12:30",
     "isMessageRead": True, "hasAttachments": False},
    {"id": 103, "subject": "Raumänderung", "preview": "R205 → R301",
     "sender": "Sekretariat", "date": "2026-10-05T07:00", "read": False},
]

FILTER_ROOMS = {"rooms": [{"room": {"id": 1, "shortName": "R101", "longName": "Room 101"}},
                          {"room": {"id": 2, "shortName": "R205", "displayName": "Room 205"}},
                          {"room": {"id": 3, "shortName": "AULA", "longName": "Festsaal"}},
                          "junk"]}
FILTER_CLASSES = {"classes": [
    {"class": {"id": 1, "shortName": CLASS, "longName": "4. Jahrgang Informatik"},
     "classTeacher1": {"shortName": "TCH1", "longName": "Anna Alpha"},
     "classTeacher2": {"shortName": "TCH10", "displayName": "Kurt Kappa"}},
    {"class": {"id": 2, "shortName": "4BHIF", "longName": ""}},
]}
OWN_CLASSES = {"students": [
    {"student": {"id": 1, "shortName": "other"}, "classes": [{"class": {"shortName": "1A"}}]},
    {"student": {"id": PERSON, "shortName": "erika"},
     "classes": [{"class": {"shortName": CLASS}}, {"class": {}}]},
]}

REST = "/WebUntis/api/rest/view/v1"


def _base() -> dict:
    """The main scenario: a student account that works."""
    s = {
        "username": USER,
        "password": PASSWORD,
        "mobile_key": MOBILE_KEY,
        "claims": {"person_id": PERSON, "roles": "STUDENT", "username": USER,
                   "tenant_id": "123"},
        "routes": {
            f"GET {REST}/app/data": {"json": app_data()},
            f"GET {REST}/timetable/entries": {"kind": "timetable_entries", "days": grid_days()},
            f"GET {REST}/timetable/filter?resourceType=STUDENT&timetableType=MY_TIMETABLE":
                {"json": OWN_CLASSES},
            f"GET {REST}/timetable/filter?resourceType=ROOM&timetableType=STANDARD":
                {"json": FILTER_ROOMS},
            f"GET {REST}/timetable/filter?resourceType=CLASS&timetableType=STANDARD":
                {"json": FILTER_CLASSES},
            f"GET {REST}/timetable/filter?resourceType=SUBJECT&timetableType=STANDARD":
                {"status": 403, "json": {"errorCode": "FORBIDDEN"}},
            f"GET {REST}/timetable/filter?resourceType=TEACHER&timetableType=STANDARD":
                {"status": 403, "text": "Forbidden"},
            f"GET {REST}/messages": {"json": {"incomingMessages": MESSAGES}},
            "GET /WebUntis/api/exams": {"json": {"data": {"exams": EXAMS}}},
            "GET /WebUntis/api/homeworks/lessons": {"json": {"data": HOMEWORK}},
            "GET /WebUntis/api/classreg/absences/students": {"json": {"data": ABSENCES}},
            "RPC getTimetable": {"kind": "rpc_timetable", "lessons": rpc_lessons()},
        },
        "school_search": {
            "Demo": {"json": {"result": {"schools": [
                {"server": "x.webuntis.com", "loginName": "demo_school",
                 "displayName": "Demo School", "address": "Graz"}]}}},
            "HTL": {"json": {"result": {"schools": [
                {"server": "x.webuntis.com", "loginName": "htl_a",
                 "displayName": "HTL A", "address": "Wien"},
                {"server": "y.webuntis.com", "loginName": "htl_b", "displayName": "HTL B"},
                {"server": "x.webuntis.com", "loginName": "htl_c", "address": ""}]}}},
            "x": {"json": {"result": {"schools": [
                {"server": "X.webuntis.com", "loginName": "only_school",
                 "displayName": "Only School"}]}}},
            "y": {"json": {"result": {"schools": [
                {"server": "y.webuntis.com", "loginName": "a"},
                {"server": "y.webuntis.com", "loginName": "b"}]}}},
            "Space": {"json": {"result": {"schools": [
                {"server": "Z.webuntis.com", "loginName": "Muster Schule+1/ä",
                 "displayName": "Musterschule", "address": "Beispielstadt, Österreich"},
                {"server": "z.webuntis.com", "displayName": "No login name"}]}}},
            "Too": {"json": {"error": {"code": -6003, "message": "too many results"}}},
            "Err": {"json": {"error": {"code": -1, "message": "server says no"}}},
            "Bad": {"json": {"result": {"schools": [{"server": "evil.example.com",
                                                      "loginName": "z"}]}}},
            "Down": {"status": 503, "text": "unavailable"},
        },
    }
    return s


def school(**overrides) -> dict:
    """The main scenario, or a variant of it ({"extends": "school", ...}):
    top-level keys replace the base ones, "routes" are merged into the base
    routes (a null route removes one). See resolve()."""
    if not overrides:
        return _base()
    return {"extends": "school", **overrides}


def resolve(scenario: dict, scenarios: dict) -> dict:
    if "extends" not in scenario:
        return scenario
    base = copy.deepcopy(resolve(scenarios[scenario["extends"]], scenarios))
    for key, value in scenario.items():
        if key == "extends":
            continue
        if key == "routes":
            base["routes"] = {**base["routes"], **value}
            base["routes"] = {k: v for k, v in base["routes"].items() if v is not None}
        else:
            base[key] = value
    return base


def changed_school() -> dict:
    """The school a little later: a cancellation, a room change, a new exam
    and new homework (for --changes)."""
    days = copy.deepcopy(grid_days())
    for d in days:
        if d["date"] == "2026-10-14":
            d["gridEntries"][0]["status"] = "CANCELLED"
            d["gridEntries"][3]["position3"] = [{"current": _el("ROOM", "R301", "ADDED"),
                                                 "removed": _el("ROOM", "R101", "REMOVED")}]
        if d["date"] == "2026-10-06":
            d["gridEntries"][1]["status"] = "REGULAR"           # back to normal
            d["gridEntries"][2]["position1"] = [{"current": _el("TEACHER", "TCH4", "ADDED"),
                                                 "removed": _el("TEACHER", "TCH1", "REMOVED")}]
        if d["date"] == "2026-10-15":
            d["gridEntries"] = d["gridEntries"][:-1]
        if d["date"] == "2026-10-16":
            d["gridEntries"].append(_entry(date(2026, 10, 16), 3, "LAB", "TCH4", "R201",
                                           status="ADDITIONAL"))
    exams = [e for e in EXAMS if e["id"] != 3] + [
        {"id": 9, "examType": "TEST", "name": "", "examDate": 20261016, "startTime": 750,
         "endTime": 840, "subject": "NET", "teachers": ["TCH7"], "rooms": ["R202"]}]
    homework = copy.deepcopy(HOMEWORK)
    homework["homeworks"].append(
        {"id": 7, "lessonId": 11, "date": 20261006, "dueDate": 20261009,
         "text": "Worksheet   on   quadratic equations, all exercises from page twelve "
                 "to page fifteen", "remark": "", "completed": False, "attachments": []})
    return school(routes={
        f"GET {REST}/timetable/entries": {"kind": "timetable_entries", "days": days},
        "GET /WebUntis/api/exams": {"json": {"data": {"exams": exams}}},
        "GET /WebUntis/api/homeworks/lessons": {"json": {"data": homework}},
    })


def all_scenarios() -> dict[str, dict]:
    return {
        "school": school(),
        "changed": changed_school(),
        "rpc": school(routes={f"GET {REST}/timetable/entries":
                              {"status": 500, "text": "Internal Server Error " + "x" * 300}}),
        "rpc_empty": school(routes={f"GET {REST}/timetable/entries":
                                    {"kind": "timetable_entries", "days": []},
                                    "RPC getTimetable": {"json": {"error": {
                                        "code": -8509, "message": "no right"}}}}),
        "broken": school(routes={
            "GET /WebUntis/api/exams": {"status": 500, "text": "exam backend down"},
            "GET /WebUntis/api/homeworks/lessons": {"status": 403, "text": "no homework"},
            "GET /WebUntis/api/classreg/absences/students": {"status": 404, "json": {}},
            f"GET {REST}/messages": {"status": 502, "text": ""},
            f"GET {REST}/timetable/filter?resourceType=STUDENT&timetableType=MY_TIMETABLE":
                {"status": 500, "text": "filter down"},
        }),
        "nodata": school(routes={
            f"GET {REST}/app/data": {"json": {"user": {"person": {"id": PERSON}}}},
            f"GET {REST}/timetable/entries": {"kind": "timetable_entries", "days": []},
            "RPC getTimetable": {"kind": "rpc_timetable", "lessons": []},
            "GET /WebUntis/api/exams": {"json": {"data": {}}},
            "GET /WebUntis/api/homeworks/lessons": {"json": {}},
            "GET /WebUntis/api/classreg/absences/students": {"json": {"data": {}}},
            f"GET {REST}/messages": {"json": {}},
        }),
        "parent": school(claims={"roles": "LEGAL_GUARDIAN", "username": "mama"},
                         routes={f"GET {REST}/app/data": {"json": app_data(
                             person={"id": 1, "displayName": "Mama Beispiel"},
                             students=[{"id": PERSON, "displayName": "Erika Beispiel"}])}}),
        "teacher": school(claims={"person_id": 77, "roles": "TEACHER"},
                          routes={f"GET {REST}/app/data": {"json": app_data(
                              person={"id": 77})}}),
        "noperson": school(claims={"roles": "STUDENT"},
                           routes={f"GET {REST}/app/data": {"json": {"user": {}}}}),
        "waf": school(login_status=403),
        "down": school(routes={f"GET {REST}/app/data": {"kind": "connect_error",
                                                        "message": "All connection attempts failed"}}),
        "expired": school(expired=["auth-old"]),
        "unreachable": school(unreachable="All connection attempts failed"),
    }
