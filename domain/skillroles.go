package domain

import (
	"slices"
	"strings"
)

type RoleSkills struct {
	Platform []SkillID
	Core     []SkillID
	Also     []SkillID
}

func ids(names string) []SkillID {
	fields := strings.Fields(names)
	out := make([]SkillID, len(fields))
	for i, f := range fields {
		out[i] = SkillID(f)
	}
	return out
}

var platformSkills = ids("hand-in-your-work ask-the-owner plan-for-the-floor review-with-the-verdict research-with-sources keep-what-the-next-one-needs speak-in-the-room write-the-document find-the-edge-cases flag-the-risk change-safely scv-docs share-with-the-owner watch-and-schedule set-up-a-project run-the-app")

var roleSkills = map[Role]RoleSkills{
	RoleHost: {
		Platform: ids("ask-the-owner plan-for-the-floor keep-what-the-next-one-needs speak-in-the-room scv-docs share-with-the-owner watch-and-schedule set-up-a-project run-the-app"),
		Core:     ids("grilling to-tickets principle-sequence-verifiable-units principle-outcome-oriented-execution prioritization-frameworks"),
		Also:     ids("prioritize-features product-strategy create-prd sprint-plan opportunity-solution-tree outcome-roadmap pre-mortem wayfinder triage domain-modeling grill-me grill-with-docs principle-exhaust-the-design-space interrogate"),
	},
	RoleArchitect: {
		Platform: ids("hand-in-your-work ask-the-owner keep-what-the-next-one-needs speak-in-the-room write-the-document scv-docs share-with-the-owner"),
		Core:     ids("codebase-design domain-modeling to-spec architect principle-model-the-domain principle-boundary-discipline principle-redesign-from-first-principles diagram-design technical-writing"),
		Also:     ids("security-audit archify improve-codebase-architecture principle-exhaust-the-design-space principle-foundational-thinking principle-minimize-reader-load principle-type-system-discipline prototype grill-with-docs state-machine blast-radius interrogate how why humanizer unslop no-ai-slop docx pdf pptx xlsx"),
	},
	RolePM: {
		Platform: ids("hand-in-your-work ask-the-owner plan-for-the-floor research-with-sources keep-what-the-next-one-needs write-the-document scv-docs share-with-the-owner"),
		Core:     ids("create-prd user-stories job-stories prioritize-features analyze-feature-requests opportunity-solution-tree outcome-roadmap north-star-metric diagram-design"),
		Also:     ids("wwas product-vision product-strategy lean-canvas business-model beachhead-segment market-segments market-sizing ideal-customer-profile user-personas user-segmentation value-proposition value-prop-statements positioning-ideas customer-journey-map interview-script summarize-interview survey-design brainstorm-ideas-existing brainstorm-ideas-new brainstorm-experiments-existing brainstorm-experiments-new identify-assumptions-existing identify-assumptions-new prioritize-assumptions prioritization-frameworks brainstorm-okrs metrics-dashboard pre-mortem stakeholder-map sprint-plan retro release-notes summarize-meeting test-scenarios sentiment-analysis cohort-analysis ab-test-analysis sql-queries monetization-strategy pricing-strategy gtm-strategy gtm-motions growth-loops competitive-battlecard competitor-analysis swot-analysis pestle-analysis porters-five-forces ansoff-matrix startup-canvas strategy-red-team product-name grammar-check dummy-dataset archify"),
	},
	RoleBuilder: {
		Platform: ids("hand-in-your-work ask-the-owner keep-what-the-next-one-needs speak-in-the-room write-the-document find-the-edge-cases change-safely scv-docs share-with-the-owner"),
		Core:     ids("ponytail karpathy-guidelines tdd diagnosing-bugs principle-prove-it-works principle-fix-root-causes principle-test-behavior-not-implementation no-comments"),
		Also:     ids("security-audit principle-subtract-before-you-add principle-laziness-protocol principle-type-system-discipline principle-boundary-discipline principle-minimize-reader-load principle-build-the-lever principle-make-operations-idempotent principle-migrate-callers-then-delete-legacy-apis git-guardrails-claude-code codebase-design domain-modeling how why unslop technical-writing humanizer dummy-dataset sql-queries test-scenarios docx pdf pptx xlsx design-taste-frontend impeccable better-ui better-layout better-typography better-colors better-accessibility better-writing build-design hallmark"),
	},
	RoleQA: {
		Platform: ids("hand-in-your-work ask-the-owner keep-what-the-next-one-needs speak-in-the-room write-the-document find-the-edge-cases change-safely scv-docs share-with-the-owner"),
		Core:     ids("test-scenarios principle-test-behavior-not-implementation diagnosing-bugs break tdd principle-prove-it-works"),
		Also:     ids("security-audit dummy-dataset sql-queries better-accessibility state-machine interrogate blast-radius benchmark-checklist principle-explain-the-number grammar-check summarize-meeting retro"),
	},
	RoleReviewer: {
		Platform: ids("review-with-the-verdict keep-what-the-next-one-needs"),
		Core:     ids("security-audit ponytail-review interrogate blast-radius principle-test-behavior-not-implementation principle-prove-it-works principle-boundary-discipline principle-minimize-reader-load"),
		Also:     ids("principle-fix-root-causes principle-type-system-discipline principle-subtract-before-you-add no-comments better-interface interface-review better-accessibility benchmark-checklist ponytail-audit improve-codebase-architecture how why"),
	},
	RoleResearcher: {
		Platform: ids("ask-the-owner research-with-sources keep-what-the-next-one-needs speak-in-the-room scv-docs share-with-the-owner"),
		Core:     ids("research principle-explain-the-number competitor-analysis competitor-profiling customer-research market-sizing summarize-interview humanizer"),
		Also:     ids("no-ai-slop unslop technical-writing survey-design interview-script sentiment-analysis cohort-analysis ab-test-analysis swot-analysis pestle-analysis porters-five-forces reverse-engineer-marketing marketing-council value-proposition ideal-customer-profile user-segmentation docx pdf xlsx sql-queries dummy-dataset diagram-design"),
	},
	RoleLegal: {
		Platform: ids("hand-in-your-work ask-the-owner research-with-sources keep-what-the-next-one-needs write-the-document flag-the-risk scv-docs share-with-the-owner"),
		Core:     ids("draft-nda privacy-policy grammar-check copy-editing docx pdf"),
		Also:     ids("humanizer unslop technical-writing no-ai-slop pre-mortem strategy-red-team stakeholder-map summarize-meeting"),
	},
	RoleGrowth: {
		Platform: ids("hand-in-your-work ask-the-owner research-with-sources keep-what-the-next-one-needs write-the-document scv-docs share-with-the-owner"),
		Core:     ids("product-marketing copywriting cro seo-audit content-strategy emails analytics ab-testing pricing launch"),
		Also:     ids("marketing-plan marketing-ideas marketing-loops marketing-psychology marketing-council ads ad-creative ai-seo aso attribution churn-prevention co-marketing cold-email community-marketing competitors competitor-profiling conversion-tracking copy-editing directory-submissions events free-tools image influencer-marketing lead-magnets link-building offers onboarding paywalls popups programmatic-seo prospecting public-relations referrals reverse-engineer-marketing revops sales-enablement schema signup site-architecture sms social video humanizer no-ai-slop unslop gtm-strategy gtm-motions growth-loops ab-test-analysis cohort-analysis metrics-dashboard north-star-metric"),
	},
	RoleDevops: {
		Platform: ids("hand-in-your-work ask-the-owner keep-what-the-next-one-needs speak-in-the-room write-the-document find-the-edge-cases change-safely scv-docs share-with-the-owner"),
		Core:     ids("security-audit git-guardrails-claude-code principle-make-operations-idempotent principle-separate-before-serializing-shared-state blast-radius principle-prove-it-works diagram-design"),
		Also:     ids("principle-fix-root-causes principle-laziness-protocol principle-subtract-before-you-add principle-boundary-discipline diagnosing-bugs how why technical-writing ponytail archify"),
	},
	RoleUX: {
		Platform: ids("hand-in-your-work ask-the-owner research-with-sources keep-what-the-next-one-needs speak-in-the-room write-the-document find-the-edge-cases change-safely scv-docs share-with-the-owner"),
		Core:     ids("better-interface better-accessibility better-layout better-typography better-colors better-writing better-ui impeccable design-taste-frontend diagram-design"),
		Also:     ids("build-design hallmark archify state-machine break variant interface-review explain-interface principle-experience-first customer-journey-map user-personas interview-script summarize-interview survey-design logo-design image video humanizer"),
	},
}

func ShippedSkillIDs() []SkillID { return slices.Clone(platformSkills) }

func SkillsOfRole(role Role) RoleSkills {
	r := roleSkills[role]
	return RoleSkills{Platform: slices.Clone(r.Platform), Core: slices.Clone(r.Core), Also: slices.Clone(r.Also)}
}

type SkillTier string

const (
	TierCore SkillTier = "core"
	TierAlso SkillTier = "also"
)

type SkillRecommendation struct {
	Role Role
	Tier SkillTier
}

func SkillRecommendations(id SkillID) []SkillRecommendation {
	var out []SkillRecommendation
	for _, role := range Roles() {
		r := roleSkills[role]
		switch {
		case slices.Contains(r.Core, id):
			out = append(out, SkillRecommendation{Role: role, Tier: TierCore})
		case slices.Contains(r.Also, id):
			out = append(out, SkillRecommendation{Role: role, Tier: TierAlso})
		}
	}
	return out
}

func DefaultSkillRoles(id SkillID, shipped bool) []Role {
	var out []Role
	for _, role := range Roles() {
		if SkillOnByDefault(id, role, shipped) {
			out = append(out, role)
		}
	}
	return out
}

func SkillOnByDefault(id SkillID, role Role, shipped bool) bool {
	r := roleSkills[role]
	if shipped {
		return slices.Contains(r.Platform, id)
	}
	return slices.Contains(r.Core, id) && !slices.Contains(platformSkills, id)
}
