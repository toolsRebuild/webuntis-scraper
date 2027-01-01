"""Function-level golden cases: (module, function, case, args, kwargs).

Arguments are written in the canonical JSON of capture_golden.py ($date,
$datetime, $set, $tuple tags). `call` maps a case to the Python function;
a few "virtual" functions drive a stateful API (the school picker, the
setup wizard) through a scripted sequence and return what it did.
"""
from __future__ import annotations

import copy
import importlib

from .scenarios import MOBILE_KEY

D = lambda s: {"$date": s}                      # noqa: E731
DT = lambda s: {"$datetime": s}                 # noqa: E731

MON, TUE, WED, THU, FRI, SAT = ("2026-10-05", "2026-10-06", "2026-10-07", "2026-10-08",
                                "2026-10-09", "2026-10-10")
GRID = [{"start": "07:50", "end": "08:40"}, {"start": "08:45", "end": "09:35"},
        {"start": "09:40", "end": "10:30"}, {"start": "10:45", "end": "11:35"},
        {"start": "11:40", "end": "12:30"}]


def E(day, start, end, subject, teacher="TCH1", room="R101", **flags):
    """A normalized REST timetable entry."""
    e = {"start": f"{day}T{start}", "end": f"{day}T{end}", "status": "REGULAR",
         "type": "NORMAL_TEACHING_PERIOD",
         "subjects": [{"short": subject, "long": subject.title()}] if subject else [],
         "teachers": [{"short": teacher, "long": "Teacher " + teacher}] if teacher else [],
         "rooms": [{"short": room, "long": "Room " + room}] if room else [],
         "info": "", "lesson_text": "", "substitution_text": "", "notes": "",
         "is_cancelled": False, "is_exam": False, "is_event": False, "is_removed": False,
         "no_teacher": False}
    for k, v in flags.items():
        e[k] = v
    return e


TT = {"source": "rest_v1", "start": MON, "end": FRI, "own_classes": ["4AHIF"],
      "time_grid": GRID, "days": [
          {"date": MON, "status": "REGULAR", "entries": [
              E(MON, "07:50", "08:40", "MATH"), E(MON, "08:45", "09:35", "MATH"),
              E(MON, "09:40", "10:30", "ENG", status="CHANGED",
                teachers=[{"short": "TCH4", "status": "ADDED", "replaces": "TCH3",
                           "replaces_long": "Teacher Three", "long": "Teacher Four"}],
                substitution_text="Vertretung"),
              E(MON, "10:45", "11:35", "GEO", lesson_text="Karten")]},
          {"date": TUE, "status": "REGULAR", "entries": [
              E(TUE, "07:50", "08:40", "NET", room="R201"),
              E(TUE, "07:50", "08:40", "PROG", teacher="TCH2", room="R202"),
              E(TUE, "08:45", "09:35", "GEO", is_cancelled=True, status="CANCELLED"),
              E(TUE, "09:40", "10:30", "MATH", is_exam=True, status="EXAM"),
              E(TUE, "10:45", "11:35", "ETH", is_removed=True),
              E(TUE, "11:40", "12:30", "PE", room="GYM",
                rooms=[{"short": "GYM2", "status": "ADDED", "replaces": "GYM"}])]},
          {"date": WED, "status": "REGULAR", "entries": [
              E(WED, "07:50", "10:30", None, teacher="TCH5", room=None, is_event=True,
                type="EVENT", info="Wandertag"),
              E(WED, "10:45", "11:35", "NET", no_teacher=True,
                teachers=[{"short": "TCH7", "status": "REMOVED"}]),
              E(WED, "11:40", "12:30", "LAB", status="ADDITIONAL", notes="glasses")]},
          {"date": THU, "status": "REGULAR", "entries": [
              E(THU, "07:50", "08:40", "D", is_cancelled=True, status="CANCELLED"),
              E(THU, "13:30", "14:20", "PROG", status="SUBSTITUTION")]},
          {"date": SAT, "status": "REGULAR", "entries": []},
      ]}

LESSONS_TT = {"source": "jsonrpc", "start": MON, "end": TUE, "lessons": [
    {"id": 1, "date": MON, "start_time": "07:50", "end_time": "08:40", "type": "Unterricht",
     "code": "", "is_exam": False, "is_substitution": False, "is_cancelled": False,
     "subjects": [{"short": "MATH", "long": "Mathematik"}],
     "teachers": [{"short": "TCH1", "long": None}], "classes": [],
     "rooms": [{"short": "R1", "long": None}], "info": "", "text": "", "substitution_text": ""},
    {"id": 2, "date": MON, "start_time": "08:45", "end_time": "09:35", "type": "Unterricht",
     "code": "cancelled", "is_exam": False, "is_substitution": False, "is_cancelled": True,
     "subjects": [{"short": "ENG", "long": None}], "teachers": [], "classes": [], "rooms": [],
     "info": "", "text": "lstext", "substitution_text": ""},
    {"id": 3, "date": TUE, "start_time": "09:40", "end_time": "10:30", "type": "Klausur",
     "code": "irregular", "is_exam": True, "is_substitution": True, "is_cancelled": False,
     "subjects": [{"short": "D", "long": None}], "teachers": [{"short": "TCH2", "long": None}],
     "classes": [], "rooms": [], "info": "", "text": "", "substitution_text": "Supplierung"},
]}

EXAMS = {"source": "api", "exams": [
    {"id": 1, "date": "2026-10-01", "start_time": "07:50", "end_time": "08:40",
     "name": "Test 1", "type": "TEST", "text": "", "grade": "1",
     "subjects": [{"short": "MATH", "long": None}], "teachers": [{"short": "TCH1", "long": None}],
     "classes": [], "rooms": [{"short": "R101", "long": None}]},
    {"id": 2, "date": WED, "start_time": "09:40", "end_time": "10:30", "name": "",
     "type": "SA", "text": "", "grade": "", "subjects": [{"short": "ENG", "long": "English"}],
     "teachers": [], "classes": [], "rooms": []},
    {"id": 3, "date": "2026-11-20", "start_time": None, "end_time": None, "name": "Präsentation",
     "type": None, "text": "", "grade": "", "subjects": [], "teachers": [], "classes": [],
     "rooms": [{"short": "AULA", "long": None}]},
    {"id": 4, "date": None, "name": "undated", "subjects": []},
]}

HOMEWORK = {"source": "api", "items": [
    {"id": 1, "date": "2026-09-29", "due_date": TUE, "text": "Read chapter three of the "
     "novel and write a well-structured summary of about two hundred words.\n\nBring it.",
     "remark": " see  moodle ", "completed": False,
     "subjects": [{"short": "ENG", "long": "English"}], "teachers": [{"short": "TCH3", "long": None}],
     "attachments": [{"id": 1}]},
    {"id": 2, "date": "2026-09-28", "due_date": "2026-10-01", "text": "Exercises 4.1–4.7",
     "remark": "", "completed": False, "subjects": [{"short": "MATH", "long": None}],
     "teachers": [{"short": "TCH1", "long": None}], "attachments": []},
    {"id": 3, "date": "2026-09-30", "due_date": "2026-10-14", "text": "Linked list",
     "remark": "", "completed": True, "subjects": [{"short": "PROG", "long": None}],
     "teachers": [], "attachments": [{"id": 1}, {"id": 2}]},
    {"id": 4, "date": MON, "due_date": None, "text": "", "remark": "", "completed": False,
     "subjects": [], "teachers": [], "attachments": []},
    {"id": 5, "date": MON, "due_date": "2026-10-20", "text": "a-very-long-hyphenated-"
     "word-that-goes-on-and-on-and-on-and-on-and-on-and-on " + "x" * 120,
     "remark": "", "completed": False, "subjects": [{"short": "D", "long": None}],
     "teachers": [{"short": "TCH5", "long": None}], "attachments": []},
]}

ABSENCES = {"source": "api", "start": "2026-09-07", "end": "2027-07-02", "time_grid": GRID,
            "items": [
    {"id": 1, "start_date": "2026-09-15", "end_date": "2026-09-15", "start_time": "08:00",
     "end_time": "10:40", "reason": "Arzt", "text": "Arzttermin", "is_excused": True,
     "excuse_status": "entsch.", "excuse_text": "note from parents"},
    {"id": 2, "start_date": "2026-09-25", "end_date": "2026-09-29", "start_time": "10:45",
     "end_time": "09:35", "reason": "Krankheit", "text": "Grippe, mehrere Tage zu Hause "
     "geblieben und dann noch einen Tag länger wegen Fieber, insgesamt eine lange Zeit.",
     "is_excused": False, "excuse_status": "offen", "excuse_text": ""},
    {"id": 3, "start_date": "2026-10-03", "end_date": "2026-10-03", "start_time": None,
     "end_time": None, "reason": "", "text": "", "is_excused": False, "excuse_status": None,
     "excuse_text": ""},
    {"id": 4, "start_date": TUE, "end_date": None, "start_time": "09:40", "end_time": "",
     "reason": "", "text": "", "is_excused": False, "excuse_status": "  ", "excuse_text": "x"},
]}

MESSAGES = {"source": "rest_v1", "items": [{"id": 1, "read": False}, {"id": 2, "read": True},
                                           {"id": 3, "read": False}]}


def payload(**sections):
    meta = sections.pop("meta", None) or {
        "school": "demo_school", "server": "x", "user": "Erika Beispiel",
        "generated_at": TUE, "window": {"start": MON, "end": FRI}}
    return {"meta": meta, **sections}


FULL = payload(timetable=TT, exams=EXAMS, homework=HOMEWORK, absences=ABSENCES,
               messages=MESSAGES)
# Stored once (func/shared/<name>.json) and referenced as {"$ref": name}.
SHARED = {"FULL": FULL, "TT": TT, "LESSONS_TT": LESSONS_TT, "EXAMS": EXAMS,
          "HOMEWORK": HOMEWORK, "ABSENCES": ABSENCES}


def call(module: str, func: str, args: list, kwargs: dict):
    if module == "school_picker" and func == "Picker":
        return _picker_session(*args)
    if module == "school_picker" and func == "run":
        return _picker_run(*args)
    if module == "setup_wizard" and func == "run":
        return _wizard_run(*args)
    if module == "summary" and func == "_Style":
        from untis.summary import _Style
        st = _Style(*args)
        return [getattr(st, m)(*a) for m, *a in kwargs["calls"]]
    if module == "completion" and func == "Option":
        from untis.completion import Option
        o = Option(**args[0])
        return {"long": o.long, "short": o.short}
    if module == "config" and func == "ScraperConfig":
        from untis.config import ScraperConfig
        cfg = ScraperConfig(**args[0])
        cfg.derived_urls()
        d = cfg.to_dict()
        return {k: d[k] for k in ("server", "school", "base_url", "login_url")}
    if module == "untis_client" and func in ("_weeks", "_decode_jwt_claims", "_time_grid",
                                              "_with_reasons", "_school_year_bound",
                                              "_to_untis_date", "_to_iso_date"):
        pass
    mod = importlib.import_module(f"untis.{module}")
    fn = getattr(mod, func)
    args = copy.deepcopy(args)
    return fn(*args, **kwargs)


class _Search:
    def __init__(self, answers):
        self.answers = answers
        self.terms = []

    def __call__(self, term):
        import httpx
        from untis.setup_wizard import SetupError
        self.terms.append(term)
        a = self.answers.get(term, [])
        if isinstance(a, dict) and "$raise" in a:
            kind, msg = a["$raise"], a.get("message", "")
            if kind == "setup":
                raise SetupError(msg)
            if kind == "http":
                raise httpx.ConnectError(msg)
            raise ValueError(msg)
        return a


def _picker_session(answers, query, ops):
    from untis.school_picker import Picker
    search = _Search(answers)
    p = Picker(search, query)
    out = []
    for op, *a in ops:
        if op == "stale":
            out.append(p.stale)
        elif op == "choice":
            out.append(p.choice())
        elif op == "render":
            out.append(p.render(*a))
        elif op == "state":
            out.append({"query": p.query, "selected": p.selected, "message": p.message,
                        "results": p.results})
        else:
            out.append(getattr(p, op)(*a))
    return {"results": out, "searched": search.terms}


def _picker_run(answers, query, reads, width):
    from untis.school_picker import Picker, run
    reads = list(reads)
    timeouts, written = [], []

    def read(timeout):
        timeouts.append(timeout)
        if not reads:
            raise EOFError("script exhausted")
        return reads.pop(0)

    try:
        result = run(Picker(_Search(answers), query), read, written.append, width,
                     clock=lambda: 0.0)
    except KeyboardInterrupt:
        result = {"$raised": "KeyboardInterrupt"}
    return {"result": result, "timeouts": timeouts, "written": "".join(written)}


def _wizard_run(argv, asks, stdin, search_answers, verify):
    import io
    from untis import setup_wizard
    from untis.untis_client import LoginError, WebUntisError
    asks = list(asks)
    asked, outs = [], []

    def ask(prompt):
        asked.append(prompt)
        if not asks:
            raise EOFError
        return asks.pop(0)

    def secret(prompt):
        asked.append("(secret) " + prompt)
        if not asks:
            raise EOFError
        return asks.pop(0)

    async def fake_verify(server, school, username, password, mobile_key=""):
        if verify.get("raise") == "login":
            raise LoginError(verify["message"])
        if verify.get("raise") == "webuntis":
            raise WebUntisError(verify["message"])
        return verify.get("who", "?")

    code = setup_wizard.run(argv, ask=ask, ask_secret=secret, stdin=io.StringIO(stdin),
                            out=outs.append, search=_Search(search_answers),
                            verify=fake_verify, pick=None)
    return {"code": code, "out": outs, "asked": asked}


# --------------------------------------------------------------------------
def cases():
    c = []

    def add(module, func, name, *args, **kwargs):
        c.append((module, func, name, list(args), kwargs))

    # --- config -------------------------------------------------------------
    for i, v in enumerate(["en", "de", "DE ", "auto", None, "", "fr", 5, "Auto"]):
        add("config", "resolve_language", f"v{i}", v)
    for i, loc in enumerate(["de-AT", "fr_FR", "", "DE", "en-US", "-x"]):
        add("config", "resolve_language", f"auto{i}", "auto", loc)
    for i, v in enumerate([0, 20, "5", " 7 ", "all", " ALL ", -1, "-3", "x", True, 2.5,
                           None, "", "1e3", "٣"]):
        add("config", "parse_keep", f"v{i}", v)
    for i, kw in enumerate([{"server": "mese", "school": "htl"}, {"server": "a"},
                            {"server": "", "school": "s", "base_url": "keep"}]):
        add("config", "ScraperConfig", f"c{i}", kw)
    for i, (v, d) in enumerate([(True, False), ("yes", False), (" On ", False), ("no", True),
                                (0, True), (2.5, False), (None, True), ([], False)]):
        add("config", "_coerce_bool", f"v{i}", v, d)

    # --- dates --------------------------------------------------------------
    today = D(TUE)
    for i, t in enumerate(["2026-10-12", "12.10.2026", "12.10.", "12.10", " 5.1. ",
                           "05.01.", "29.02.", "29.02.2028", "31.04.", "1.13.", "x",
                           "2026-13-01", "20261012", "12.10.26", "", "2026-W41-1",
                           "31.12.", "1.1"]):
        add("dates", "parse_date", f"t{i}", t, today)
    add("dates", "parse_date", "dec_wrap", "05.01.", D("2026-12-20"))
    add("dates", "parse_date", "jan_wrap", "20.12.", D("2026-01-05"))
    for i, (t, o) in enumerate([(TUE, 0), (TUE, 1), ("2026-10-11", 0), ("2026-10-05", -1)]):
        add("dates", "week_range", f"w{i}", D(t), o)
    for i, (h, by) in enumerate([({"date": "a", "due_date": "b"}, True),
                                 ({"date": "a", "due_date": "b"}, False),
                                 ({"date": "a"}, True), ({"due_date": None}, False), ({}, True)]):
        add("dates", "homework_date", f"h{i}", h, by)
    add("dates", "active_spans", "grid", TT)
    add("dates", "active_spans", "lessons", LESSONS_TT)
    add("dates", "active_spans", "empty", {})
    add("dates", "active_spans", "none_day", {"days": [{"entries": [E(MON, "07:50", "08:40",
                                                                     "X")]}]})
    for i, (first, after) in enumerate([(MON, None), (MON, DT(f"{MON}T11:35")),
                                        (MON, DT(f"{MON}T11:34")), (THU, None),
                                        ("2026-10-10", None), (TUE, DT(f"{TUE}T23:00"))]):
        add("dates", "pick_school_day", f"p{i}", TT, D(first), after)
    add("dates", "pick_school_day", "lessons", LESSONS_TT, D(MON), DT(f"{MON}T09:00"))
    add("dates", "trim_timetable", "grid", {**TT, "raw": {"days": [{"date": MON},
                                                                   {"date": WED}]}},
        D(TUE), D(WED))
    add("dates", "trim_timetable", "lessons", LESSONS_TT, D(TUE), D(TUE))
    add("dates", "trim_timetable", "bare", {"x": 1}, D(TUE), D(TUE))
    add("dates", "school_days", "grid", TT)
    add("dates", "school_days", "lessons", LESSONS_TT)
    for n in (-1, 0, 1, 4, 5, 6, 10, 14, 100):
        add("dates", "school_day_span", f"n{n}".replace("-", "m"), n)
    add("dates", "merge_timetables", "grid",
        {"source": "rest_v1", "start": MON, "end": TUE, "days": TT["days"][:2],
         "raw": {"days": [1]}},
        {"source": "rest_v1", "start": WED, "end": FRI, "days": TT["days"][2:], "own": 1,
         "raw": {"days": [2]}})
    add("dates", "merge_timetables", "lessons", LESSONS_TT,
        {"source": "jsonrpc", "lessons": [], "start": "", "end": ""})
    add("dates", "merge_timetables", "empty", {}, {})
    for i, t in enumerate(["today", "Heute", "tomorrow", "MORGEN.", "mon", "Montag", "di",
                           "thurs", "so", "sun.", "12.10.", "2026-10-12", "blah", " fr "]):
        add("dates", "parse_day_spec", f"t{i}", t, today)
    for i, (f, t) in enumerate([("mon", "fri"), ("fri", "mon"), (None, "fri"), ("wed", None),
                                ("12.10.", "mon"), ("12.10.", "01.10."), (None, None),
                                ("today", "tomorrow"), ("sun", "sat"), ("x", None),
                                ("mon", "y"), ("tomorrow", "today")]):
        add("dates", "resolve_from_to", f"r{i}", f, t, today)
    for i, (back, fwd, lo, hi) in enumerate([(0, 2, MON, "2026-10-12"), (1, 1, MON, FRI),
                                             (0, 9, MON, FRI), (5, 0, MON, FRI),
                                             (0, 0, MON, FRI), (2, 3, MON, SAT)]):
        add("dates", "school_day_window", f"w{i}", TT, today, back, fwd, D(lo), D(hi))

    # --- normalize ----------------------------------------------------------
    from golden import scenarios as sc
    raw_days = [d for d in sc.grid_days() if MON <= d["date"] <= FRI]
    add("normalize", "normalize_timetable_grid", "week", {"days": raw_days}, {"$set": ["4AHIF"]})
    add("normalize", "normalize_timetable_grid", "no_own", {"days": raw_days[1:2]}, None)
    add("normalize", "normalize_timetable_grid", "other_class",
        {"days": raw_days[1:2]}, {"$set": ["1A"]})
    add("normalize", "normalize_timetable_grid", "odd", {"days": [
        {"date": MON, "gridEntries": [
            {"status": "CANCEL", "position1": None, "position3": [
                {"removed": {"type": "CLASS", "shortName": "4A", "status": "REMOVED"}}],
             "position2": [{"current": {"type": "STUDENT_GROUP", "shortName": "g"}},
                           {"current": {"type": "SUBJECT", "shortName": "M",
                                        "displayName": "Mathe", "status": "REGULAR"}},
                           {"current": {"type": "ROOM", "shortName": "R", "status": "ADDED"},
                            "removed": {"type": "ROOM", "shortName": "Q"}}]},
            {"duration": {}, "type": "EXAM", "position5": [], "position6": [
                {"current": {"type": "TEACHER", "shortName": "T", "longName": "TT"}}]},
            {}]},
        {"gridEntries": None}, {}]}, {"$set": []})
    add("normalize", "normalize_timetable_grid", "empty", {})
    for i, lesson in enumerate(sc.rpc_lessons()[5:12]):
        add("normalize", "normalize_timetable_lesson", f"l{i}", lesson)
    for i, lesson in enumerate([
            {}, {"date": 0, "startTime": 5, "endTime": "1230", "actType": "Prüfung",
                 "lsw": "x", "info": None},
            {"date": "2026-10-05", "startTime": "07:50", "endTime": 12345,
             "activityType": "Vertretung Entfall", "code": "", "su": [{"name": "M"}]},
            {"date": 2026105, "startTime": "", "lstype": "ex", "activityType": "Substitution",
             "ro": [{"name": "R", "displayname": "Raum"}]},
            {"date": "x", "startTime": 0, "endTime": None, "activityType": "Cancel Exam"}]):
        add("normalize", "normalize_timetable_lesson", f"odd{i}", lesson)
    for i, ex in enumerate(sc.EXAMS + [
            {}, {"date": 20261001, "su": [{"name": "M", "longname": "Mathe"}],
                 "te": [{"name": "T"}], "kl": None, "ro": []},
            {"examDate": 0, "date": 20261002, "subject": None, "teachers": None,
             "rooms": ["", "R1", None], "studentClass": [], "name": "n", "text": None},
            {"subject": "", "teachers": "AB"}]):
        add("normalize", "normalize_exam", f"e{i}", ex)
    hw = [{**h, "lesson": {"subject": "ENG", "lessonType": "Unterricht"},
           "teacher": {"name": "TCH3"}} for h in sc.HOMEWORK["homeworks"]]
    for i, h in enumerate(hw + [{}, {"text": None, "remark": None, "completed": 1,
                                     "lesson": None, "teacher": {}, "attachments": None}]):
        add("normalize", "normalize_homework", f"h{i}", h)
    for i, ab in enumerate(sc.ABSENCES["absences"] + [
            {}, {"createDate": -5, "excuse": None, "isExcused": 0, "startTime": 0},
            {"createDate": 1.5e12, "excuseStatus": "", "excuse": {"excuseStatus": "ok"}},
            {"createDate": "123", "startDate": "2026-10-01"}]):
        add("normalize", "normalize_absence", f"a{i}", ab)
    for i, m in enumerate(sc.MESSAGES + [{}, {"sender": None, "isMessageRead": None,
                                              "read": True},
                                         {"sender": {}, "read": 0, "hasAttachments": "yes"},
                                         {"sender": {"name": "N"}, "isMessageRead": 1}]):
        add("normalize", "normalize_message", f"m{i}", m)
    for i, v in enumerate([None, "", 0, 20261005, "20261005", "2026-10-05", "2026105",
                           2026100511, False, 1.5]):
        add("normalize", "_untis_date", f"v{i}", v)
    for i, v in enumerate([None, "", 0, 750, "0750", "07:50", 12345, "75", 5, "abc", False]):
        add("normalize", "_untis_time", f"v{i}", v)
    for i, v in enumerate([None, 0, -1, 1757923200000, 1757923200123, 1.5e12, "1", True,
                           1791273000999]):
        add("normalize", "_epoch_ms", f"v{i}", v)

    # --- filters ------------------------------------------------------------
    for i, t in enumerate(["MATH", "math, ENG", " a ,, b ,", "", " , ", None, "Ä,ö"]):
        add("filters", "parse_subjects", f"t{i}", t)
    add("filters", "subject_names", "e0", {"subjects": [{"short": " MATH ", "long": "Mathe"},
                                                        {"short": None, "long": "X"}, {}]})
    add("filters", "subject_names", "e1", {})
    for i, (only, exc) in enumerate([(["math"], None), (None, ["mathe"]), (["x"], ["math"]),
                                     (None, None), ([], []), (["math"], ["math"])]):
        add("filters", "keep", f"k{i}", {"subjects": [{"short": "MATH", "long": "Mathe"}]},
            only, exc)
        add("filters", "keep", f"empty{i}", {"subjects": []}, only, exc)
    for i, (only, exc) in enumerate([(["math"], None), (None, ["eng", "geo"]), (None, None),
                                     (["english"], ["x"])]):
        add("filters", "filter_payload", f"p{i}", FULL, only, exc)
        add("filters", "filter_payload", f"l{i}", payload(timetable=LESSONS_TT), only, exc)
    add("filters", "filter_payload", "errors",
        payload(timetable={"error": "x", "days": []}, exams={"error": "e"},
                homework={"items": None}), ["math"], None)

    # --- names --------------------------------------------------------------
    add("names", "use_long_names", "full", FULL)
    add("names", "use_long_names", "lessons", payload(timetable=LESSONS_TT))
    add("names", "use_long_names", "empty", {})
    add("names", "collect_names", "full", FULL)
    add("names", "collect_names", "lessons", payload(timetable=LESSONS_TT, exams={}))
    flt = {"rooms": sc.FILTER_ROOMS["rooms"], **sc.FILTER_CLASSES,
           "subjects": [{"subject": {"shortName": "M", "longName": "Mathe"}},
                        {"subject": {"shortName": "M", "longName": ""}},
                        {"subject": {"shortName": " E ", "displayName": " English "}}],
           "teachers": [{"teacher": {"shortName": "TCH1"}}, {"teacher": None}]}
    add("names", "names_from_filter", "full", flt)
    add("names", "names_from_filter", "empty", {})
    names = {"$dict": [[["teacher", "TCH1"], "Anna Alpha"], [["subject", "MATH"], "Mathematics"],
                       [["room", "R101"], "Room 101"], [["class", "4AHIF"], ""],
                       [["subject", "MAT"], "Mathematik Teil 2"], [["teacher", "math"], ""],
                       [["room", "AULA"], "Festsaal"]]}
    for i, q in enumerate(["TCH1", "math", "mat", "Ma", "festsaal", "room", "", "  ",
                           "xyz", "4ahif", "alpha", "aula"]):
        add("names", "lookup", f"q{i}", names, q)
    add("names", "format_who", "two", [["teacher", "TCH1", "Anna Alpha"],
                                       ["subject", "MATHEMATIK", ""]])
    add("names", "format_who", "none", [])
    add("names", "format_who", "uni", [["room", "Ö1", "Raum Ö"], ["class", "4A", "x"]])

    # --- exporter -----------------------------------------------------------
    nested = {"meta": {"user": "Ä 😀", "raw": {"id": 1}}, "list": [{"raw": 1, "a": [1.0, 2.5,
              1e-07, 1e16, 123456789012345678901234567890, -0.0, True, None, "x\ny\t\"\\"]}],
              "raw": "top", "empty": {}, "e2": [], "u": " \x7f\x01"}
    add("exporter", "dump_json", "pretty", nested)
    add("exporter", "dump_json", "compact", nested, pretty=False)
    add("exporter", "dump_json", "raw", nested, keep_raw=True)
    add("exporter", "dump_json", "raw_compact", nested, pretty=False, keep_raw=True)
    add("exporter", "_strip_raw", "nested", nested)

    # --- summary ------------------------------------------------------------
    for i, (t, lang, kw) in enumerate([("cancelled", "de", {}), ("now · {left} left", "de",
                                        {"left": "5 min"}), ("x {y}", "en", {"y": 1}),
                                       ("Legend", "fr", {}), ("due {day}", "de", {"day": "Mo"})]):
        add("summary", "tr", f"t{i}", t, lang, **kw)
    for i, m in enumerate(["auto", "always", "never", "x"]):
        add("summary", "resolve_color", f"m{i}", m)
    add("summary", "_Style", "on", True, "de", calls=[
        ["bold", "x"], ["dim", ""], ["red", "r"], ["yellow", "y"], ["magenta", "m"],
        ["blue", "b"], ["cyan", "c"], ["strike", "s"], ["green", "g"], ["role", "exam", "e"],
        ["role", "nope", "n"], ["t", "cancelled"], ["t", " (for {name})", ]])
    add("summary", "_Style", "off", False, calls=[["bold", "x"], ["role", "gone", "y"]])
    for i, m in enumerate([0, 5, 59, 60, 65, 120, 125, -3]):
        add("summary", "_fmt_minutes", f"m{i}", m)
    add("summary", "_days_rows", "grid", TT)
    add("summary", "_days_rows", "lessons", LESSONS_TT)
    for color in (False, True):
        cn = "color" if color else "plain"
        for lang in ("en", "de"):
            for layout in ("days", "oneline", "table"):
                add("summary", "render_summary", f"{layout}_{cn}_{lang}", FULL, color=color,
                    now=DT("2000-01-01T12:00:00"), layout=layout, width=100, lang=lang)
        for hm in ("07:00", "07:55", "08:42", "10:00", "11:40", "12:40", "23:00"):
            for layout in ("days", "table"):
                add("summary", "render_summary", f"{layout}_{cn}_live_{hm.replace(':', '')}",
                    FULL, color=color, now=DT(f"{TUE}T{hm}:00"), layout=layout, width=100)
        add("summary", "render_summary", f"days_{cn}_live_mon", FULL, color=color,
            now=DT(f"{MON}T09:00:00"), layout="days")
        add("summary", "render_summary", f"table_{cn}_live_wed", FULL, color=color,
            now=DT(f"{WED}T10:50:00"), layout="table", width=100)
        add("summary", "render_summary", f"table_{cn}_narrow", FULL, color=color,
            now=DT("2000-01-01T12:00:00"), layout="table", width=40)
        add("summary", "render_summary", f"table_{cn}_lessons", payload(timetable=LESSONS_TT),
            color=color, now=DT(f"{MON}T08:00:00"), layout="table", width=120)
        add("summary", "render_summary", f"days_{cn}_lessons", payload(timetable=LESSONS_TT),
            color=color, now=DT(f"{MON}T08:00:00"))
        add("summary", "render_summary", f"oneline_{cn}_lessons", payload(timetable=LESSONS_TT),
            color=color, layout="oneline")
        add("summary", "render_legend", f"{cn}_en", color, "en")
        add("summary", "render_legend", f"{cn}_de", color, "de")
    two_weeks = copy.deepcopy(TT)
    two_weeks["days"].append({"date": "2026-10-12", "entries": [
        E("2026-10-12", "07:50", "08:40", "MATH"), E("2026-10-12", "15:00", "15:50", "LATE")]})
    two_weeks["time_grid"] = []
    add("summary", "render_summary", "table_two_weeks", payload(timetable=two_weeks),
        color=False, now=DT("2000-01-01T12:00:00"), layout="table", width=100)
    add("summary", "render_summary", "oneline_no_grid", payload(timetable=two_weeks),
        color=False, layout="oneline")
    add("summary", "render_summary", "errors",
        payload(timetable={"error": "HTTP 500"}, exams={"error": "x"}, homework={},
                absences={"error": "a"}, messages={"error": "m"}), color=False)
    add("summary", "render_summary", "oneline_error", payload(timetable={"error": "boom"}),
        color=True, layout="oneline")
    add("summary", "render_summary", "empty_window",
        payload(timetable={"days": []}, meta={"window": {"start": MON, "end": MON,
                                                         "note": "next school day"},
                                              "cached_at": f"{TUE}T09:00:00"}),
        color=False, now=DT(f"{TUE}T10:05:00"))
    add("summary", "render_summary", "note_cached",
        payload(timetable=TT, meta={"user": "U", "school": "S",
                                    "window": {"start": TUE, "end": TUE, "note": "next school day"},
                                    "cached_at": f"{TUE}T10:04:30"}),
        color=True, now=DT(f"{TUE}T10:05:00"))
    add("summary", "render_summary", "cached_old",
        payload(timetable={"days": []}, meta={"cached_at": "2026-10-05T08:00:00"}),
        color=False, now=DT(f"{TUE}T10:05:00"), lang="de")
    add("summary", "render_summary", "no_meta", {"timetable": TT}, color=False,
        now=DT("2000-01-01T12:00:00"))
    add("summary", "render_summary", "oneline_empty", payload(timetable={"days": []}),
        color=False, layout="oneline", lang="de")
    add("summary", "render_summary", "table_empty", payload(timetable={}), color=False,
        layout="table", width=80)
    add("summary", "render_summary", "counts_only",
        payload(absences={"items": [{"is_excused": True}]}, messages={"items": [{"read": True}]}),
        color=True, lang="de")
    add("summary", "render_summary", "counts_one",
        payload(absences={"items": [{"is_excused": False}]},
                messages={"items": [{"read": False}]}), color=False)
    for i, (r, today, up) in enumerate([(None, TUE, False), (None, TUE, True),
                                        ({"start": "2026-09-01", "end": "2026-12-31"}, TUE, False),
                                        ({"start": "2026-09-01", "end": "2026-12-31"}, TUE, True),
                                        ({"start": WED, "end": WED}, TUE, False)]):
        meta = {"window": r} if r else {}
        for color in (False, True):
            add("summary", "render_tests", f"t{i}_{int(color)}", payload(exams=EXAMS, meta=meta),
                color=color, today=D(today), now=DT(f"{TUE}T10:00:00"), upcoming_only=up)
    add("summary", "render_tests", "empty", payload(exams={"exams": []}, meta={
        "window": {"start": TUE, "end": "2027-07-02"}, "cached_at": f"{TUE}T08:00:00"}),
        color=False, today=D(TUE), now=DT(f"{TUE}T10:00:00"))
    add("summary", "render_tests", "error", payload(exams={"error": "HTTP 500"}), color=True,
        today=D(TUE))
    add("summary", "render_tests", "one", payload(exams={"exams": EXAMS["exams"][1:2]}),
        color=False, today=D(TUE))
    for color in (False, True):
        for w in (100, 40, 10):
            add("summary", "render_homework", f"w{w}_{int(color)}", payload(homework=HOMEWORK),
                color=color, today=D(TUE), now=DT(f"{TUE}T10:00:00"), width=w)
    add("summary", "render_homework", "empty", payload(homework={"items": []}, meta={
        "cached_at": f"{TUE}T08:00:00"}), color=False, today=D(TUE), now=DT(f"{TUE}T10:00:00"))
    add("summary", "render_homework", "error", payload(homework={"error": "e"}), color=False,
        today=D(TUE))
    for t in ["", "a\x1b[1mb\x1b[0m", "\x1b[31;9mx\x1b[0m\x1b[m"]:
        add("summary", "_plain", f"p{len(t)}", t)
    for i, (s, w) in enumerate([("abc", 5), ("abcdef", 4), ("\x1b[1mab\x1b[0m", 3),
                                ("\x1b[1mabcd\x1b[0m", 3), ("x", 0), ("äöü", 2)]):
        add("summary", "_fit", f"f{i}", s, w)
    for i, d in enumerate([TUE, "2026-10-04", "2026-10-07", "2026-11-01", "2026-09-01"]):
        add("summary", "_relative_day", f"d{i}", D(d), D(TUE))
    for i, (a, b) in enumerate([("07:50", "08:40"), ("10:00", "09:00"), ("00:00", "24:00")]):
        add("summary", "_minutes_between", f"m{i}", a, b)
    for i, ts in enumerate(["2026-10-06T10:05:00", "2026-10-06T10:04:01",
                            "2026-10-06T09:05:00", "2026-10-05T10:05:00", "2026-10-07T00:00:00"]):
        add("summary", "_cache_age", f"c{i}", ts, DT(f"{TUE}T10:05:00"))
        add("summary", "_cache_age", f"c{i}_de", ts, DT(f"{TUE}T10:05:00"), "de")

    # --- now ----------------------------------------------------------------
    for hm in ("06:00", "07:50", "08:40", "08:43", "09:40", "10:29", "11:00", "12:30",
               "12:31", "23:59"):
        st = {"$datetime": f"{TUE}T{hm}:00"}
        add("now", "now_state", f"tue_{hm.replace(':', '')}", TT, D(TUE), st)
        add("now", "answer", f"text_{hm.replace(':', '')}", payload(
            timetable=TT, meta={"window": {"start": TUE}}), "text", D(TUE), st)
        add("now", "answer", f"json_{hm.replace(':', '')}", payload(
            timetable=TT, meta={"window": {"start": TUE}}), "json", D(TUE), st)
        add("now", "answer", f"waybar_{hm.replace(':', '')}", payload(
            timetable=TT, meta={"window": {"start": TUE}}), "waybar", D(TUE), st)
        add("now", "answer", f"waybar_idle_{hm.replace(':', '')}", payload(
            timetable=TT, meta={"window": {"start": TUE}}), "waybar", D(TUE), st,
            idle_empty=True)
        add("now", "answer", f"text_idle_{hm.replace(':', '')}", payload(
            timetable=TT, meta={"window": {"start": TUE}}), "text", D(TUE), st,
            idle_empty=True)
    for day in (MON, WED, THU, "2026-10-10"):
        add("now", "answer", f"other_{day}", payload(timetable=TT, meta={"window": {
            "start": day}}), "text", D("2026-10-04"), DT("2026-10-04T12:00:00"))
        add("now", "answer", f"waybar_other_{day}", payload(timetable=TT, meta={"window": {
            "start": day}}), "waybar", D("2026-10-04"), DT("2026-10-04T12:00:00"))
    add("now", "answer", "lessons", payload(timetable=LESSONS_TT, meta={"window": {
        "start": MON}}), "json", D(MON), DT(f"{MON}T08:00:00"))
    add("now", "answer", "nothing", payload(timetable={}), "json", D(MON),
        DT(f"{MON}T08:00:00"))
    for i, m in enumerate([-5, 0, 12, 59, 60, 65, 600]):
        add("now", "short_minutes", f"m{i}", m)
    for i, w in enumerate([{}, {"window": {}}, {"window": {"start": WED}},
                           {"window": {"start": "garbage"}}, {"window": {"start": ""}}]):
        add("now", "target_day", f"t{i}", {"meta": w}, D(TUE))
    add("now", "has_anything", "no", {"now": None, "next": None})
    add("now", "has_anything", "yes", {"now": None, "next": {"x": 1}})

    # --- dayinfo ------------------------------------------------------------
    for i, t in enumerate(["next", "Nächster", "naechster.", "today", "mon", "tue", "Di",
                           "sun", "12.10.", "2026-10-01", "nope", "morgen"]):
        add("dayinfo", "query_day", f"q{i}", t, D(TUE))
    spans = [["07:50", "08:40"], ["08:45", "09:35"], ["11:40", "12:30"], ["13:30", "14:20"]]
    add("dayinfo", "free_periods", "nogrid", spans)
    add("dayinfo", "free_periods", "grid", spans, [[g["start"], g["end"]] for g in GRID] +
        [["12:35", "13:25"], ["13:30", "14:20"]])
    add("dayinfo", "free_periods", "empty", [])
    add("dayinfo", "free_periods", "overlap", [["08:00", "10:00"], ["09:00", "09:30"],
                                               ["10:14", "11:00"], ["11:15", "12:00"]])
    add("dayinfo", "free_periods", "grid_merge", [["07:50", "08:40"], ["13:30", "14:20"]],
        [["07:50", "08:40"], ["08:45", "09:35"], ["10:00", "10:30"], ["13:30", "14:20"]])
    for d in (MON, TUE, WED, THU, FRI, SAT):
        add("dayinfo", "day_info", f"d{d}", TT, D(d))
    add("dayinfo", "day_info", "lessons", LESSONS_TT, D(MON))
    add("dayinfo", "day_info", "nogrid", {"days": TT["days"]}, D(MON))
    info = {"date": MON, "start": "07:50", "end": "11:35", "first": "MATH",
            "free": [{"start": "08:40", "end": "09:00"}, {"start": "10:00", "end": "10:45"}]}
    for what in ("start", "end", "free"):
        add("dayinfo", "format_answer", what, info, what)
        add("dayinfo", "format_answer", f"none_{what}", None, what)
    add("dayinfo", "format_answer", "nofree", {**info, "free": []}, "free")

    # --- holidays -----------------------------------------------------------
    for i, h in enumerate(sc.HOLIDAYS + [{}, {"start": "2026-10-01T00", "end": "2026-10-02",
                                              "name": None}, {"start": 20261001, "end": 1}]):
        add("holidays", "normalize_holiday", f"h{i}", h)
    add("holidays", "normalize_holidays", "all", sc.HOLIDAYS + ["junk", None])
    add("holidays", "normalize_holidays", "since", sc.HOLIDAYS, D("2026-09-07"))
    add("holidays", "normalize_holidays", "none", None)
    norm = [{"id": i, "name": n, "start": s, "end": e} for i, (n, s, e) in enumerate([
        ("Herbstferien", "2026-10-27", "2026-10-31"), ("Nationalfeiertag", "2026-10-26",
                                                       "2026-10-26"),
        ("Allerseelen", "2026-11-02", "2026-11-02"), ("Brücke", "2026-11-04", "2026-11-04"),
        ("Weihnachten", "2026-12-24", "2027-01-06"), ("Silvester", "2026-12-31", "2026-12-31"),
        ("Old", "2026-07-04", "2026-09-06")])]
    add("holidays", "merge_breaks", "all", norm)
    add("holidays", "merge_breaks", "empty", [])
    for t in ("2026-09-01", TUE, "2026-10-26", "2026-10-29", "2026-10-31", "2026-11-03",
              "2027-01-06", "2027-01-07"):
        add("holidays", "upcoming", f"t{t}", norm, D(t))
        add("holidays", "is_holiday", f"t{t}", D(t), norm)
        add("holidays", "school_days_until", f"t{t}", D("2026-12-24"), D(t), norm)
        for h in norm[:5]:
            add("holidays", "countdown", f"t{t}_{h['id']}", h, D(t), norm)
    for t in (TUE, "2026-10-25", "2026-10-28", "2026-10-31", "2027-01-07"):
        for color in (False, True):
            for nxt in (False, True):
                add("holidays", "render_holidays", f"t{t}_{int(color)}{int(nxt)}",
                    payload(holidays={"items": norm}), color=color, today=D(t),
                    now=DT(f"{t}T10:00:00"), next_only=nxt)
    add("holidays", "render_holidays", "error", payload(holidays={"error": "e"}), color=True,
        today=D(TUE))
    add("holidays", "render_holidays", "none", payload(holidays={"items": []}), color=False,
        today=D(TUE))
    add("holidays", "render_holidays", "none_next", payload(holidays={}), color=True,
        today=D(TUE), next_only=True)
    add("holidays", "render_holidays", "cached", payload(
        holidays={"items": norm}, meta={"cached_at": f"{TUE}T09:00:00"}), color=False,
        today=D(TUE), now=DT(f"{TUE}T10:00:00"))
    add("holidays", "render_holidays", "cached_no_now", payload(
        holidays={"items": norm}, meta={"cached_at": f"{TUE}T09:00:00"}), color=False,
        today=D(TUE))

    # --- absences -----------------------------------------------------------
    for i, a in enumerate(ABSENCES["items"] + [{}, {"start_date": "2026-10-10",
                                                    "end_date": "2026-10-11"},
                                               {"start_date": "2026-10-10", "end_date":
                                                "2026-10-09", "start_time": "10:00"}]):
        add("absences", "absence_days", f"a{i}", a)
        add("absences", "count_lessons", f"a{i}", a, GRID)
        add("absences", "status", f"a{i}", a)
    add("absences", "count_lessons", "nogrid", ABSENCES["items"][0], [])
    add("absences", "totals", "grid", ABSENCES["items"], GRID)
    add("absences", "totals", "nogrid", ABSENCES["items"], [])
    add("absences", "totals", "empty", [], GRID)
    for i, (s, e, t) in enumerate([(None, None, TUE), ("2026-09-01", None, TUE),
                                   ("2026-09-01", "2026-12-31", TUE),
                                   ("2026-09-01", "2026-09-30", TUE),
                                   ("2025-09-01", "2026-09-30", TUE),
                                   ("2026-09-01", TUE, TUE)]):
        add("absences", "range_label", f"r{i}", s, e, D(t))
    for color in (False, True):
        for w in (100, 30):
            add("absences", "render_absences", f"w{w}_{int(color)}",
                payload(absences=ABSENCES, meta={"cached_at": f"{TUE}T09:00:00"}),
                color=color, today=D(TUE), now=DT(f"{TUE}T10:00:00"), width=w)
    add("absences", "render_absences", "nogrid", payload(absences={**ABSENCES, "time_grid": []}),
        color=False, today=D(TUE), width=100)
    add("absences", "render_absences", "empty", payload(absences={"items": []}), color=False,
        today=D(TUE), width=100)
    add("absences", "render_absences", "error", payload(absences={"error": "x"}), color=True,
        today=D(TUE), width=100)

    # --- changes ------------------------------------------------------------
    now = DT("2026-10-03T09:00:00")
    snap_a = payload(timetable=TT, exams=EXAMS, homework=HOMEWORK,
                     meta={"window": {"start": MON, "end": FRI}})
    tt_b = copy.deepcopy(TT)
    tt_b["days"][0]["entries"][0]["is_cancelled"] = True
    tt_b["days"][0]["entries"][1]["teachers"] = [{"short": "TCH9"}]
    tt_b["days"][0]["entries"][1]["rooms"] = []
    tt_b["days"][0]["entries"][2]["status"] = "REGULAR"
    tt_b["days"][0]["entries"][2]["teachers"] = [{"short": "TCH3"}]
    del tt_b["days"][1]["entries"][5]
    tt_b["days"][2]["entries"].append(E(WED, "13:30", "14:20", "NEW", status="ADDITIONAL"))
    tt_b["days"][3]["entries"].append(E(THU, "15:00", "15:50", "OUT"))
    ex_b = {"exams": EXAMS["exams"][1:] + [
        {"date": THU, "subjects": [{"short": "NET"}], "name": "", "start_time": "07:50"},
        {"date": "2026-12-01", "subjects": [], "name": "far"}]}
    hw_b = {"items": HOMEWORK["items"][1:] + [
        {"due_date": None, "subjects": [{"short": "X"}], "text": "  new\n  homework " * 10},
        {"due_date": THU, "subjects": [], "text": None}]}
    snap_b = payload(timetable=tt_b, exams=ex_b, homework=hw_b,
                     meta={"window": {"start": TUE, "end": "2026-10-20"}})
    add("changes", "snapshot", "a", snap_a, "srv/school/user", now)
    add("changes", "snapshot", "b", snap_b, "acc", now)
    add("changes", "snapshot", "empty", {}, "", now)
    add("changes", "snapshot", "lessons", payload(timetable=LESSONS_TT), "a", now)
    c.append(("changes", "diff_payloads", "ab", [snap_a, snap_b, "a", now], {}))
    c.append(("changes", "diff_payloads", "ba", [snap_b, snap_a, "a", now], {}))
    c.append(("changes", "diff_payloads", "same", [snap_a, snap_a, "a", now], {}))
    for i, ch in enumerate([{"date": TUE, "time": "07:50", "subject": "MATH", "text": "x"},
                            {"date": "", "time": "", "subject": "LONGSUBJECT", "text": "y"},
                            {"date": TUE, "time": "", "subject": "", "text": "z"}]):
        add("changes", "format_change", f"c{i}", ch)

    # --- cache --------------------------------------------------------------
    for i, t in enumerate(["90s", "10m", "2h", "1d", "5", " 1.5 H ", "0", "10x", "", "m",
                           "-5m", "1.25m", "3D", None]):
        add("cache", "parse_duration", f"t{i}", t)
    add("cache", "slice_payload", "full", FULL, D(TUE), D(WED), "note", f"{TUE}T09:00:00")
    add("cache", "slice_payload", "due", FULL, D("2026-10-01"), D(TUE), "", "x",
        homework_by_due_date=True)
    add("cache", "slice_payload", "errors", payload(timetable={"error": "e"}, exams={},
                                                    homework={"error": 1}), D(TUE), D(TUE),
        "", "s")
    c.append(("cache", "offline_window_cfg", "cases", [FULL], {}))
    c.append(("cache", "from_cache_cfg", "cases", [FULL], {}))

    # --- live ---------------------------------------------------------------
    for i, t in enumerate(["5m", "60s", "59s", "1", "90s", "2h", "x", "0.5"]):
        add("live", "parse_interval", f"t{i}", t)
    for i, (m, tty, env) in enumerate([("auto", True, {}), ("auto", True, {"NO_COLOR": ""}),
                                       ("auto", False, {}), ("never", True, {}),
                                       ("always", False, {})]):
        add("live", "color_mode", f"m{i}", m, tty, env)
    for s in (0, 1, 59, 60, 90, 300, 3600, 3661, 5400, 86400):
        add("live", "format_interval", f"s{s}", s)
    for i, (up, iv, err) in enumerate([(f"{TUE}T10:00:00", 300, None), (None, 60, None),
                                       (f"{TUE}T10:00:00", 5400, "boom")]):
        add("live", "footer", f"f{i}", DT(up) if up else None, iv, DT(f"{TUE}T23:58:00"), err)
    for i, (b, s, cl) in enumerate([("body\n\n", "status", True), ("", "status", False),
                                    ("x", "s", False)]):
        add("live", "frame", f"f{i}", b, s, cl)

    # --- completion ---------------------------------------------------------
    for i, t in enumerate([None, "==SUPPRESS==", "Show stuff.", "Print a script, e.g. untis "
                           "--x. More text here.", "Path (default: /home/x/config.json) here.",
                           "A " * 50, "Short! Next", "What? yes", "no end", "  spaced   out  "]):
        add("completion", "short_help", f"t{i}", t)
    add("completion", "short_help", "limit", "abcdefghij klm", 8)
    add("completion", "Option", "o", {"flags": ["-s", "--short", "--no-short", "-x-"]})

    # --- untis_client helpers -----------------------------------------------
    for i, (a, b) in enumerate([(TUE, TUE), (MON, "2026-10-25"), ("2026-10-25", MON),
                                ("2026-10-11", "2026-10-12"), ("2026-12-28", "2027-01-04")]):
        add("untis_client", "_weeks", f"w{i}", D(a), D(b))
    from golden.fake import jwt
    for i, t in enumerate([jwt({"person_id": 1, "roles": "STUDENT"}), "a.b", "", None,
                           "x.!!!.y", "a." + "WzFd" + ".c", "  " + jwt({"a": 1}) + "\n",
                           "a.eyJhIjogMX0.c"]):
        add("untis_client", "_decode_jwt_claims", f"t{i}", t)
    add("untis_client", "_time_grid", "app", sc.app_data())
    add("untis_client", "_time_grid", "odd", {"currentSchoolYear": {"timeGrid": {"units": [
        {"startTime": 1000, "endTime": 1050}, {"startTime": 5, "endTime": None},
        {"endTime": 100}, {"startTime": 0, "endTime": 50}]}}})
    add("untis_client", "_time_grid", "empty", {})
    add("untis_client", "_with_reasons", "abs", sc.ABSENCES["absences"],
        sc.ABSENCES["absenceReasons"])
    for i, (v, w) in enumerate([("2026-09-07", "start"), ("x", "end"), (None, "end"),
                                ("2027-07-02", "end")]):
        add("untis_client", "_school_year_bound", f"b{i}",
            {"currentSchoolYear": {"dateRange": {w: v}}}, w)

    # --- setup_wizard -------------------------------------------------------
    for i, u in enumerate(["https://mese.webuntis.com/WebUntis/?school=htl#/basic/login",
                           "mese.webuntis.com/today", "https://MESE.WebUntis.com/x#/?school= a ",
                           "https://webuntis.com/", "https://example.com", "  ",
                           "http://a.b.webuntis.com/?school=&school=x",
                           "https://x.webuntis.com/WebUntis/index.do#/basic/login?school=s%20t",
                           "https://x.webuntis.com:8443/?school=p"]):
        add("setup_wizard", "parse_webuntis_url", f"u{i}", u)
    schools = [{"server": "x.webuntis.com", "loginName": "a"},
               {"server": "X.WEBUNTIS.COM", "loginName": "b"}, {"server": None}, {}]
    add("setup_wizard", "schools_on_server", "x", schools, "x")
    for i, s in enumerate([{"displayName": "D", "address": "A"}, {"loginName": "L"}, {}]):
        add("setup_wizard", "describe_school", f"s{i}", s)
    for i, s in enumerate([{"server": "Mese.webuntis.com", "loginName": "l"}, {"server": "x"},
                           {}]):
        add("setup_wizard", "school_target", f"s{i}", s)
    demo = [{"server": "x.webuntis.com", "loginName": "demo", "displayName": "Demo",
             "address": "Graz"}]
    many = [{"server": "x.webuntis.com", "loginName": f"s{i}", "displayName": f"School {i}"}
            for i in range(25)]
    w = [
        ("url_no_school_many", ["--url", "x.webuntis.com", "--username", "u"], [], "pw\n",
         {"x": many}, {}),
        ("url_no_school_none", ["--url", "x.webuntis.com", "--username", "u"], [], "pw\n",
         {}, {}),
        ("bad_url", ["--url", "https://example.com", "--username", "u"], [], "pw\n", {}, {}),
        ("search_none", ["--search", "zz", "--username", "u"], [], "", {}, {}),
        ("search_many_noninteractive", ["--search", "s", "--username", "u"], [], "",
         {"s": many}, {}),
        ("search_pick_bad", ["--search", "s"], ["99"], "", {"s": many}, {}),
        ("search_pick_eof", ["--search", "s"], [], "", {"s": many}, {}),
        ("search_err", ["--search", "s"], [], "", {"s": {"$raise": "setup",
                                                       "message": "school search failed: x"}},
         {}),
        ("search_http", ["--search", "s", "--username", "u"], [], "",
         {"s": {"$raise": "http", "message": "boom"}}, {}),
        ("ask_url_eof", [], [], "", {}, {}),
        ("ask_url_bad", [], ["nope"], "", {}, {}),
        ("missing_password", ["--url", "x.webuntis.com/?school=a", "--username", "u"], [], "",
         {}, {}),
        ("missing_username", ["--url", "x.webuntis.com/?school=a"], ["  ", "pw"], "", {}, {}),
        ("login_failed", ["--url", "x.webuntis.com/?school=a", "--username", "u"], [], "pw\n",
         {}, {"raise": "login", "message": "WebUntis rejected the username or password."}),
        ("network", ["--url", "x.webuntis.com/?school=a", "--username", "u"], [], "pw\n",
         {}, {"raise": "webuntis", "message": "HTTP 500"}),
        ("bad_school_target", ["--search", "s", "--username", "u"], [], "",
         {"s": [{"server": "nope", "loginName": "z"}]}, {}),
    ]
    link = f"untis://setschool?url=x.webuntis.com&school=a&user=max&key={MOBILE_KEY}"
    key_argv = ["--url", "x.webuntis.com/?school=a", "--mobile-key", "--dir", "/dev/null/x"]
    bad = {"raise": "login", "message": "WebUntis rejected the Untis Mobile key."}
    w += [
        ("key_link", key_argv, [link], "", {}, bad),
        ("key_asks_username", key_argv, [MOBILE_KEY, " max "], "", {}, bad),
        ("key_username_eof", key_argv, [MOBILE_KEY], "", {}, bad),
        ("key_username_empty", key_argv, [MOBILE_KEY, " "], "", {}, bad),
        ("key_invalid", key_argv, ["pässword"], "", {}, bad),
        ("key_eof", key_argv, [], "", {}, bad),
    ]
    for name, argv, asks, stdin, ans, ver in w:
        c.append(("setup_wizard", "run", name, [argv, asks, stdin, ans, ver], {}))

    # --- mobile_key ---------------------------------------------------------
    for t in (0, 59, 1111111109, 1234567890, 20000000000):
        add("mobile_key", "one_time_code", f"t{t}", MOBILE_KEY, t)
    for i, k in enumerate(["GEZDGNBVGY3TQOJQ", "gezd gnbv-gy3t qojq", "GEZA====", "GEZDG", "GE",
                           "", "A", "ABC", "ABCDEF", "A=BC", "01890189", "ä", "===="]):
        add("mobile_key", "one_time_code", f"k{i}", k, 59)
    for i, text in enumerate([f" {MOBILE_KEY}\n", link, link.replace("untis", "UNTIS", 1),
                              link + "#x", link.replace("max", "a%20b+c"),
                              link.replace("user=max", "user="), "untis://setschool",
                              "untis://setschool?user=max", "untis://setschool?key=n0pe",
                              "untis://[", link.replace("user=max", "user=&user=max"),
                              "https://x.webuntis.com/", "", "s3cret!"]):
        add("mobile_key", "parse", f"p{i}", text)

    # --- school_picker ------------------------------------------------------
    for i, t in enumerate(["https://demo.webuntis.com/today", "demo.webuntis.com/WebUntis",
                           "HTTP://X", "demo school", "", " x.WEBUNTIS.com "]):
        add("school_picker", "looks_like_url", f"t{i}", t)
    for i, s in enumerate([{"displayName": "D", "address": "1 T"}, {"loginName": "x"}, {}]):
        add("school_picker", "describe", f"s{i}", s)
    for i, (t, w) in enumerate([("abc", 5), ("abcdef", 5), ("abc", 0), ("äöüß", 3)]):
        add("school_picker", "_cut", f"c{i}", t, w)
    for i, t in enumerate(["abc", "\x1b[A\x1b[B\x1bOA\x1bOB", "\r\n\x7f\x08\x03\x1b\x04\x10\x0e\x15",
                           "a\x1b[1;5Cb", "\x1b[3~x", "\x1b[", "\x1b[12", "ä😀"]):
        add("school_picker", "parse_keys", f"t{i}", t)
    sch = [{"server": "demo.webuntis.com", "loginName": f"school-{i}",
            "displayName": f"Demo School {i}", "address": f"{1000 + i} Town"} for i in range(1, 15)]
    answers = {"demo": sch, "de": sch[:3], "one": sch[:1],
               "broad": {"$raise": "setup", "message": "too many schools match 'broad'; be more specific"},
               "fail": {"$raise": "setup", "message": "school search failed: x"},
               "net": {"$raise": "http", "message": "down"},
               "val": {"$raise": "value", "message": "bad json"}}
    c.append(("school_picker", "Picker", "session", [answers, "", [
        ["state"], ["stale"], ["type", "d\x00e\tm"], ["state"], ["stale"], ["refresh"], ["state"],
        ["stale"], ["choice"], ["render", 80, 10], ["move", 1], ["move", -2], ["state"],
        ["render", 30, 3], ["type", "o"], ["stale"], ["choice"], ["refresh"], ["state"],
        ["backspace"], ["refresh"], ["state"], ["clear"], ["refresh"], ["state"],
        ["type", "x"], ["refresh"], ["state"], ["render"], ["type", "https://x.webuntis.com"],
        ["refresh"], ["state"], ["choice"], ["render", 20, 2]]], {}))
    c.append(("school_picker", "Picker", "errors", [answers, " broad ", [
        ["refresh"], ["state"], ["render", 80, 5], ["clear"], ["type", "fail"], ["refresh"],
        ["state"], ["clear"], ["type", "net"], ["refresh"], ["state"], ["clear"],
        ["type", "val"], ["refresh"], ["state"], ["clear"], ["type", "nothing"], ["refresh"],
        ["state"], ["clear"], ["type", "demo"], ["refresh"], ["move", -1], ["render", 60, 4],
        ["move", 5], ["render", 60, 4], ["choice"], ["clear"], ["type", "de"], ["refresh"],
        ["move", 7], ["state"], ["render", 60, 4]]], {}))
    c.append(("school_picker", "run", "pick_second", [answers, "", ["d", "e", None, "\x1b[B",
                                                                     "\r"], 80]))
    c.append(("school_picker", "run", "prefilled", [answers, "one", ["\r"], 60]))
    c.append(("school_picker", "run", "enter_stale", [answers, "", ["one\r"], 60]))
    c.append(("school_picker", "run", "url", [answers, "", ["x.webuntis.com/today", "\n"], 60]))
    c.append(("school_picker", "run", "cancel", [answers, "", ["dem", None, "\x1b"], 40]))
    c.append(("school_picker", "run", "ctrl_c", [answers, "", ["\x03"], 40]))
    c.append(("school_picker", "run", "edit", [answers, "", ["demx", "\x7f", None, "\x15",
                                                             "one", None, "\x10\x0e\r"], 80]))
    c.append(("school_picker", "run", "enter_nothing", [answers, "", ["\r", "zz", "\r", None,
                                                                      "\x04"], 50]))
    return c


def _diff_payloads(a, b, account, now):
    from untis import changes
    return changes.diff(changes.snapshot(a, account, now), changes.snapshot(b, account, now))


def _offline_cases(payload_):
    from untis.cache import CacheMiss, offline_window
    from untis.config import ScraperConfig
    from datetime import date, datetime
    out = []
    p = copy.deepcopy(payload_)
    p["meta"]["window"] = {"start": "2026-10-01", "end": "2026-10-20"}
    today, now = date(2026, 10, 6), datetime(2026, 10, 6, 10, 0)
    for kw in [{}, {"days_forward": 0}, {"days_forward": 2, "days_back": 1},
               {"days_forward": 30}, {"calendar_days": True, "days_forward": 3},
               {"start_date": date(2026, 10, 7)},
               {"start_date": date(2026, 10, 7), "end_date": date(2026, 10, 9)},
               {"until_school_year_end": True}, {"until_school_year_end": True,
                                                 "from_school_year_start": True},
               {"pick_day": "tomorrow"}, {"pick_day": "next"}, {"pick_day": "other"}]:
        cfg = ScraperConfig(**kw)
        try:
            out.append([kw, offline_window(cfg, p, today, now)])
        except CacheMiss as exc:
            out.append([kw, exc])
    late = datetime(2026, 10, 6, 23, 0)
    cfg = ScraperConfig(pick_day="next")
    try:
        out.append(["late", offline_window(cfg, p, today, late)])
    except CacheMiss as exc:
        out.append(["late", exc])
    empty = {"meta": {}, "timetable": {"days": []}}
    for pd in ("tomorrow", "next"):
        try:
            out.append([pd, offline_window(ScraperConfig(pick_day=pd), empty, today, now)])
        except CacheMiss as exc:
            out.append([pd, exc])
    return out


def _from_cache_cases(payload_):
    from untis.cache import CacheMiss, from_cache
    from untis.config import ScraperConfig
    from datetime import date, datetime
    p = copy.deepcopy(payload_)
    p["meta"]["window"] = {"start": "2026-10-01", "end": "2026-10-20"}
    entry = {"version": 1, "saved_at": "2026-10-06T09:50:00", "account": "x/s/u", "payload": p}
    today, now = date(2026, 10, 6), datetime(2026, 10, 6, 10, 0)
    out = []
    base = dict(server="x", school="s", username="u")
    for kw, max_age in [({}, None), ({"days_forward": 2}, 600), ({"days_forward": 2}, 599),
                        ({"days_forward": 2}, 60), ({"username": "other"}, None),
                        ({"scrape_holidays": True}, None), ({"start_date": date(2026, 9, 1)}, None),
                        ({"scrape_messages": False, "scrape_absences": False,
                          "start_date": date(2026, 10, 7)}, None)]:
        cfg = ScraperConfig(**{**base, **kw})
        try:
            out.append([kw, max_age, from_cache(cfg, entry, today, now, max_age)])
        except CacheMiss as exc:
            out.append([kw, max_age, exc])
    bad = {**entry, "payload": {**p, "exams": {"error": "x"}}}
    try:
        out.append(["err", from_cache(ScraperConfig(**base), bad, today, now)])
    except CacheMiss as exc:
        out.append(["err", exc])
    return out


_orig_call = call


def call(module, func, args, kwargs):            # noqa: F811
    if module == "changes" and func == "diff_payloads":
        return _diff_payloads(*args)
    if module == "cache" and func == "offline_window_cfg":
        return _offline_cases(*args)
    if module == "cache" and func == "from_cache_cfg":
        return _from_cache_cases(*args)
    return _orig_call(module, func, args, kwargs)
