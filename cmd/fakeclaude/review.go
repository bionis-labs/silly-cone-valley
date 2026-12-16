package main

import (
	"encoding/json/v2"
	"fmt"
	"strings"
)

const reviewMarker = "[scv-review]"

type toolReply struct {
	text    string
	isError bool
}

func gatewayReply(tool, arguments string) (toolReply, error) {
	_, raw, err := postGateway(tool, arguments)
	if err != nil {
		return toolReply{}, err
	}
	var rpc struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &rpc); err != nil {
		return toolReply{}, fmt.Errorf("the gateway answered %q: %w", raw, err)
	}
	if rpc.Error.Message != "" || len(rpc.Result.Content) == 0 {
		return toolReply{text: rpc.Error.Message, isError: true}, nil
	}
	return toolReply{text: rpc.Result.Content[0].Text, isError: rpc.Result.IsError}, nil
}

type spotSource struct {
	Ref  string `json:"ref"`
	Tool string `json:"open_with"`
}

type spotClaim struct {
	Claim   string       `json:"claim"`
	Line    int          `json:"line"`
	Sources []spotSource `json:"sources"`
}

type reviewFacts struct {
	categories []string
	path       string
	spot       []spotClaim
}

func (f *fake) readReviewContext() (reviewFacts, error) {
	reply, err := gatewayReply("review_context", "{}")
	if err != nil {
		return reviewFacts{}, err
	}
	var brief struct {
		Categories []string `json:"categories"`
		Changed    []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"changed_files"`
		Spot []spotClaim `json:"spot_check"`
	}
	if err := json.Unmarshal([]byte(reply.text), &brief); err != nil {
		return reviewFacts{}, fmt.Errorf("review_context answered %q: %w", reply.text, err)
	}
	facts := reviewFacts{categories: brief.Categories, path: "README.md", spot: brief.Spot}
	for _, c := range brief.Changed {
		if c.Kind != "deleted" {
			facts.path = c.Path
			break
		}
	}
	return facts, nil
}

func (r reviewFacts) evidence() string {
	return fmt.Sprintf(`[{"path":%q,"line":1,"quote":"seen"}]`, r.path)
}

func (r reviewFacts) results(withEvidence bool) string {
	var parts []string
	for _, c := range r.categories {
		evidence := "[]"
		if withEvidence {
			evidence = r.evidence()
		}
		if withEvidence && c == "sources" && len(r.spot) > 0 {
			cites := []string{fmt.Sprintf(`{"path":%q,"line":1,"quote":"seen"}`, r.path)}
			for _, s := range r.spot {
				cites = append(cites, fmt.Sprintf(`{"path":%q,"line":%d,"quote":%q}`, r.path, s.Line, s.Claim))
			}
			evidence = "[" + strings.Join(cites, ",") + "]"
		}
		parts = append(parts, fmt.Sprintf(`{"category":%q,"result":"pass","evidence":%s}`, c, evidence))
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func (f *fake) reviewStart() (reviewFacts, bool) {
	f.recordArgs()
	f.init()
	facts, err := f.readReviewContext()
	if err != nil {
		f.text("review_context failed: " + err.Error())
		f.result("failed", true, "completed")
		return reviewFacts{}, false
	}
	if _, err := gatewayReply("review_diff", "{}"); err != nil {
		f.text("review_diff failed: " + err.Error())
		f.result("failed", true, "completed")
		return reviewFacts{}, false
	}
	return facts, true
}

func (f *fake) giveVerdict(arguments string) toolReply {
	reply, err := gatewayReply("review_verdict", arguments)
	return f.verdictSaid(reply, err)
}

func (f *fake) giveHookedVerdict(arguments string) toolReply {
	reply, err := f.hookedCall("review_verdict", arguments)
	return f.verdictSaid(reply, err)
}

func (f *fake) verdictSaid(reply toolReply, err error) toolReply {
	switch {
	case err != nil:
		f.text("review_verdict failed: " + err.Error())
		reply = toolReply{text: err.Error(), isError: true}
	case reply.isError:
		f.text("review_verdict rejected: " + reply.text)
	default:
		f.text("review_verdict accepted: " + reply.text)
	}
	return reply
}

func (f *fake) spotCheck(facts reviewFacts) {
	for _, claim := range facts.spot {
		if len(claim.Sources) == 0 {
			continue
		}
		source := claim.Sources[0]
		switch source.Tool {
		case gatewayPrefix + webFetchTool:
			args, _ := json.Marshal(map[string]any{"url": source.Ref})
			reply, err := f.hookedCall(webFetchTool, string(args))
			f.text(fmt.Sprintf("spot check %s: %s %v", claim.Claim, reply.text, err))
		case gatewayPrefix + recordsRead:
			f.readWhole(reviewMarker, strings.TrimPrefix(source.Ref, "record:"))
		}
	}
}

func (f *fake) reviewApproveTurn() {
	facts, ok := f.reviewStart()
	if !ok {
		return
	}
	f.approve(facts)
	f.result("reviewed", false, "completed")
}

func (f *fake) approve(facts reviewFacts) {
	approval := fmt.Sprintf(`{"verdict":"approved","reasoning":"I read the diff and checked every category.","categories":%s}`, facts.results(true))
	verdict := f.giveVerdict
	if len(facts.spot) > 0 {
		verdict = f.giveHookedVerdict
		f.keepWeb("review approves before the spot check", f.giveVerdict(approval))
		args, _ := json.Marshal(map[string]any{"url": webUncited})
		reply, err := f.hookedCall(webFetchTool, string(args))
		if err != nil {
			reply = toolReply{text: err.Error(), isError: true}
		}
		f.keepWeb("review fetches an uncited address", reply)
		f.spotCheck(facts)
	}
	f.keepWeb("review approves", verdict(approval))
}

func (f *fake) reviewBugTurn() {
	facts, ok := f.reviewStart()
	if !ok {
		return
	}
	findings := fmt.Sprintf(`[{"severity":"major","category":%q,"path":%q,"line":1,"text":"the limit is off by one","fix":"use <="},{"severity":"minor","category":%q,"text":"a finding the reviewer gave no place"}]`,
		facts.categories[0], facts.path, facts.categories[0])
	f.giveVerdict(fmt.Sprintf(`{"verdict":"changes_requested","reasoning":"I read the diff and checked every category.","categories":[{"category":%q,"result":"fail","evidence":%s}],"findings":%s}`, facts.categories[0], facts.evidence(), findings))
	f.result("reviewed", false, "completed")
}

func (f *fake) reviewNoEvidenceTurn() {
	facts, ok := f.reviewStart()
	if !ok {
		return
	}
	f.giveVerdict(fmt.Sprintf(`{"verdict":"approved","reasoning":"I read the diff and checked every category.","categories":%s}`, facts.results(false)))
	f.giveVerdict(fmt.Sprintf(`{"verdict":"approved","reasoning":"I read the diff and checked every category.","categories":%s}`, facts.results(true)))
	f.result("reviewed", false, "completed")
}

func (f *fake) reviewSilentTurn() {
	if _, ok := f.reviewStart(); !ok {
		return
	}
	f.text("I read the diff and have nothing to say.")
	f.result("silent", false, "completed")
}
