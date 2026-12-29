package ebet

// Every statutory figure this tool applies is here, once, with the provision
// it comes from. Source texts:
//
//	RA 12063 (Enterprise-Based Education and Training Framework Act, approved
//	7 November 2024): https://lawphil.net/statutes/repacts/ra2024/ra_12063_2024.html
//	Its implementing rules dated 28 February 2025: https://dev.lawyerly.ph/laws/99251
//
// RA 7686 (the Dual Training System Act of 1994) is repealed by RA 12063
// section 36. No figure here comes from it.

// ProgramType is one of the three kinds of EBET programme RA 12063 recognises.
type ProgramType string

const (
	General        ProgramType = "general"
	Apprenticeship ProgramType = "apprenticeship"
	Upskilling     ProgramType = "upskilling"
)

// Rule is a figure together with where it comes from, so every verdict can
// carry its basis.
type Rule struct {
	Text   string `json:"text"`
	Source string `json:"source"`
}

const (
	srcAct = "RA 12063"
	srcIRR = "RA 12063 implementing rules (28 Feb 2025)"
)

var (
	// s.4(f): General EBET is delivered within a period not exceeding six months.
	GeneralMaxMonths = 6
	RuleGeneralMax   = Rule{"General EBET runs at most 6 months", srcAct + " s.4(f)"}

	// s.11: a programme shall in no case exceed three years.
	ProgramMaxMonths = 36
	RuleProgramMax   = Rule{"No EBET programme exceeds 3 years", srcAct + " s.11"}

	// s.4(a): apprenticeship covers trainees at least 18 years old.
	ApprenticeMinAge = 18
	RuleApprentice18 = Rule{"An apprentice is at least 18", srcAct + " s.4(a)"}

	// s.13(b): apprenticeship allowance not lower than 75% of the applicable minimum wage.
	ApprenticeFloorPct = 75
	RuleFloor75        = Rule{"Apprentice allowance is at least 75% of the applicable minimum wage", srcAct + " s.13(b)"}

	// s.13(b): overtime "subject to an additional twenty-five (24%) of the
	// hourly rate". The Act's words and figure disagree; the implementing rules
	// say 25%. The tool uses 25, the higher, and says why.
	OvertimePremiumPct = 25
	RuleOvertime       = Rule{"Apprentice overtime earns 25% more per hour (the Act prints \"twenty-five (24%)\"; the rules say 25%)", srcAct + " s.13(b); " + srcIRR}

	// s.13(b): apprentice training is 8 hours a day, overtime at most 2 hours a day.
	DayMinutes         = 8 * 60
	MaxOvertimeMinutes = 2 * 60
	RuleApprenticeDay  = Rule{"An apprentice trains 8 hours a day, with at most 2 hours of overtime", srcAct + " s.13(b)"}

	// Implementing rules: 6 days a week for an apprentice.
	ApprenticeMaxDaysWeek = 6
	RuleApprenticeWeek    = Rule{"An apprentice trains at most 6 days a week", srcIRR}

	// s.13(a): General EBET training hours not over 8 a day.
	RuleGeneralDay = Rule{"General EBET training is at most 8 hours a day", srcAct + " s.13(a)"}

	// s.13(a): minors at most 40 hours a week and never overtime.
	MinorAge           = 18
	MinorMaxWeekMins   = 40 * 60
	RuleMinorOvertime  = Rule{"A minor never trains overtime (more than 8 hours in a day)", srcAct + " s.13(a)"}
	RuleMinorWeek      = Rule{"A minor trains at most 40 hours a week", srcAct + " s.13(a)"}
	RuleYearlyIncrease = Rule{"An apprentice in a programme over 1 year gets a yearly allowance increase (the Act sets no amount)", srcAct + " s.13(b)"}

	// s.13(c): upskilling trainees get full wages and benefits of a regular employee.
	RuleUpskillWage = Rule{"An upskilling trainee is paid full wages; this tool can check only the minimum-wage floor", srcAct + " s.13(c)"}

	// s.13(a): General EBET allowance covers transport, meals and agreed costs — no wage percentage.
	RuleGeneralAllowance = Rule{"General EBET allowance covers transport, meals and agreed costs; no minimum-wage percentage applies", srcAct + " s.13(a)"}

	// s.25: trainees at most 20% of regular employees, except upskilling.
	TraineeCapPct = 20
	RuleCap       = Rule{"EBET trainees (not upskilling) at most 20% of regular employees; any over that count as regular employees; TESDA may raise the cap", srcAct + " s.25"}

	// s.20: additional deduction of 50% of actual training expenses to
	// 31 Dec 2027, 75% from 1 Jan 2028, not over 5% of total direct labour
	// expenses or PHP 25 million a year, whichever is lower.
	DeductionPctTo2027   = 50
	DeductionPctFrom2028 = 75
	DeductionStepDate    = "2028-01-01"
	DeductionLaborPct    = 5
	DeductionYearCap     = Centavos(25_000_000_00)
	ActApprovedOn        = "2024-11-07"
	RuleDeduction        = Rule{"Additional deduction: 50% of actual training expenses to 31 Dec 2027, 75% from 1 Jan 2028, capped at the lower of 5% of direct labour expenses or PHP 25 million a year; the enterprise needs TESDA certification", srcAct + " s.20"}

	// s.31 and s.36: RA 7686 repealed; existing programmes valid until TESDA revalidates them.
	RuleTransitory = Rule{"RA 7686 is repealed; an existing programme stays valid until TESDA reassesses and revalidates it", srcAct + " ss.31, 36"}
)
