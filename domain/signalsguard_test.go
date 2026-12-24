package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const signalsFolder = engineRoot + "/signals"

func TestDecideRegular_AFileToolMayWriteInTheSignalsFolderInEverySpelling(t *testing.T) {
	for _, write := range []engineRead{
		{raw: signalsFolder + "/errors.jsonl"},
		{raw: signalsFolder + "/checks/disk.jsonl"},
		{raw: signalsFolder + "/README.md"},
		{raw: dataVolume + signalsFolder + "/errors.jsonl"},
		{raw: "/Users/me/Library/Application Support/SCV/Signals/errors.jsonl"},
		{raw: "/Users/me/Library/Application Support/ſcv/ſignals/errors.jsonl"},
		{raw: "../../../signals/errors.jsonl"},
		{raw: engineRoot + "/run/../signals/errors.jsonl"},
		{raw: "//Users//me/Library/Application Support/scv//signals//errors.jsonl"},
		{raw: "docs/ref.jsonl", resolved: signalsFolder + "/errors.jsonl"},
		{raw: "/Users/me/dev/link.jsonl", resolved: signalsFolder + "/errors.jsonl"},
		{raw: signalsFolder + "/out.jsonl", resolved: "/Users/me/dev/app/errors.jsonl"},
	} {
		for _, tool := range engineWriteTools {
			require.Equal(t, domain.LeftToRuntime(), write.decide(t, tool, engineScope(engineClone)), write.raw+" "+tool)
		}
	}
}

func TestDecideRegular_TheSignalsFolderOpensNothingElseInTheEngineFolder(t *testing.T) {
	for _, write := range []engineRead{
		{raw: signalsFolder},
		{raw: signalsFolder + "/"},
		{raw: signalsFolder + "x/errors.jsonl"},
		{raw: signalsFolder + ".jsonl"},
		{raw: engineRoot + "/run/signals/errors.jsonl"},
		{raw: signalsFolder + "/../run/ui-token"},
		{raw: signalsFolder + "/a/../../engine/scv.db"},
		{raw: "../../../signals/../run/ui-token"},
		{raw: dataVolume + signalsFolder + "/../run/ui-token"},
		{raw: "/Users/me/Library/Application Support/SCV/SIGNALS/../RUN/ui-token"},
		{raw: signalsFolder + "/token.jsonl", resolved: engineRoot + "/run/ui-token"},
		{raw: signalsFolder + "/db.jsonl", resolved: dataVolume + engineRoot + "/engine/scv.db"},
		{raw: signalsFolder + "/up/ui-token", resolved: engineRoot + "/run/ui-token"},
		{raw: signalsFolder + "/link/../ui-token", resolved: engineRoot + "/run/ui-token"},
		{raw: engineRoot + "/run/ui-token", resolved: signalsFolder + "/errors.jsonl"},
		{raw: "/.vol/16777232/12345/signals/errors.jsonl"},
		{raw: signalsFolder + "/x", resolved: "/.vol/16777232/12345"},
	} {
		for _, tool := range engineWriteTools {
			require.Equal(t, domain.VerdictDeny, write.decide(t, tool, engineScope(engineClone)).Verdict, write.raw+" "+write.resolved+" "+tool)
		}
	}
}
