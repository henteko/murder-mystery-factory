package state

import "slices"

// フェーズの名前。マスター(claude -p)が担当するフェーズと、Go が検査するフェーズ(ゲート)がある。
const (
	ScenarioConcept       = "scenario.concept"
	ScenarioConceptReview = "scenario.concept_review"
	ScenarioYAML          = "scenario.yaml"
	ScenarioCheck         = "scenario.check" // ゲート
	ScenarioHandouts      = "scenario.handouts"
	ScenarioConsistency   = "scenario.consistency"
	ScenarioReview        = "scenario.review"
	ScenarioTestplay      = "scenario.testplay"
	ScenarioTestplayCheck = "scenario.testplay_check" // ゲート
	SynopsisDraft         = "synopsis.draft"
	SynopsisReview        = "synopsis.review"
	PVPlan                = "pv.plan"
	PVAssets              = "pv.assets"
	PVBuild               = "pv.build"
	PVCheck               = "pv.check" // ゲート
	PVReview              = "pv.review"
	Final                 = "final" // ゲート
)

// Next は、マスターが担当するフェーズから、マスターが選べる次のフェーズ。
// 最初の要素が「前に進む」遷移。
var Next = map[string][]string{
	ScenarioConcept:       {ScenarioConceptReview},
	ScenarioConceptReview: {ScenarioYAML, ScenarioConcept},
	ScenarioYAML:          {ScenarioCheck},
	ScenarioHandouts:      {ScenarioConsistency},
	ScenarioConsistency:   {ScenarioReview, ScenarioHandouts, ScenarioYAML},
	ScenarioReview:        {ScenarioTestplay, ScenarioYAML, ScenarioHandouts},
	ScenarioTestplay:      {ScenarioTestplayCheck},
	SynopsisDraft:         {SynopsisReview},
	SynopsisReview:        {PVPlan, SynopsisDraft},
	PVPlan:                {PVAssets},
	PVAssets:              {PVBuild},
	PVBuild:               {PVCheck},
	PVReview:              {Final, PVPlan, PVAssets, PVBuild},
}

// Gates は Go が検査するフェーズ。
var Gates = map[string]bool{
	ScenarioCheck:         true,
	ScenarioTestplayCheck: true,
	PVCheck:               true,
	Final:                 true,
}

// Reviews は、前に進むためにレビューの合格が必要なフェーズと、必要なレビューの結果ファイルの接尾辞。
// 結果は feedback/<phase>-<attempt><suffix>.json に書かれる。
var Reviews = map[string][]string{
	ScenarioConceptReview: {""},
	ScenarioConsistency:   {""},
	ScenarioReview:        {""},
	SynopsisReview:        {"-spoiler", "-appeal"},
	PVReview:              {"-pv", "-spoiler"},
}

// BudgetPhases は、最初の mmcheck 合格までの制限時間(scenario_budget)の対象になるフェーズ。
var BudgetPhases = map[string]bool{
	ScenarioConcept:       true,
	ScenarioConceptReview: true,
	ScenarioYAML:          true,
}

// IsForward は from から to への遷移が「前に進む」遷移かを返す。
func IsForward(from, to string) bool {
	n := Next[from]
	return len(n) > 0 && n[0] == to
}

// Allowed は from から to へマスターが遷移できるかを返す。
func Allowed(from, to string) bool {
	return slices.Contains(Next[from], to)
}

// Ordered は、成果物の一覧や表示に使うフェーズの順番。
var Ordered = []string{
	ScenarioConcept, ScenarioConceptReview, ScenarioYAML, ScenarioCheck,
	ScenarioHandouts, ScenarioConsistency, ScenarioReview, ScenarioTestplay, ScenarioTestplayCheck,
	SynopsisDraft, SynopsisReview,
	PVPlan, PVAssets, PVBuild, PVCheck, PVReview,
	Final,
}
