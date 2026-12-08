package injected

import (
	"strings"
	"testing"
)

func TestBuildInjectionScriptIncludesModelPicker(t *testing.T) {
	script := BuildInjectionScript()
	if strings.Contains(script, "__CSS_PLACEHOLDER__") || strings.Contains(script, "__VERSION_PLACEHOLDER__") {
		t.Fatalf("unresolved placeholder in injection script")
	}
	for _, needle := range []string{
		"agy-model-picker-popup",
		"agy-model-picker-flyout",
		"data-agy-effort-tier",
		"groupModelOptions",
		"buildPickerState",
		"applyOrchestratorPlanner",
		"computeEffortTier",
		"pickBestVariant",
		"agy-sidebar-pin-btn",
		"agy-conversation-pin-button",
		"conversation-archive-button",
		"agy-sidebar-side-svg",
		"buildSidebarSideIcon",
		"agy-sidebar-swarm",
		"agy-sidebar-swarm-svg",
		"agy-sidebar-swarm-count",
		"buildSidebarSwarmIcon",
		"data-agy-swarm-running",
		"data-agy-side-has",
		"findRowPinMenuItem",
		"ensureSidebarPinButton",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("expected injection script to contain %q", needle)
		}
	}
}

func TestBuildInjectionScriptIncludesCodeBlock(t *testing.T) {
	script := BuildInjectionScript()
	for _, needle := range []string{
		"parseFenceOpen",
		"isFenceClose",
		"classifyCodeBlockParagraph",
		"computeCodeBlockAction",
		"computeInlineCodeKeyAction",
		"attachCodeBlockEditors",
		"syncEditorCodeBlocks",
		"data-agy-code-block",
		"data-agy-code-lang",
		"data-agy-code-active",
		"data-agy-code-closed",
		"execUnwrapCodeBlock",
		"parseUserMessageFencedBlocks",
		"parseInlineCodeSegments",
		"syncInlineCodeHighlights",
		"agy-inline-code",
		"agy-titlebar-quota",
		"formatTitlebarQuotaSummary",
		"renderTitlebarQuota",
		"renderUserMessageCodeBlocks",
		"renderQueuedMessageCodeBlocks",
		"agy-user-code-rendered",
		"agy-queued-code-rendered",
		"agy-user-inline-code",
		"_debugCodeBlock",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("expected injection script to contain %q", needle)
		}
	}
	for _, cssNeedle := range []string{
		`data-agy-code-block="on"`,
		`p[data-agy-code-block="1"]`,
		`data-agy-code-closed="1"`,
		`data-agy-user-code="1"`,
		`.agy-user-code-card`,
		`.agy-user-inline-code`,
		`.agy-inline-pill`,
		`.agy-queued-code-card`,
		`::highlight(agy-inline-code)`,
		`Shift+Enter to exit`,
	} {
		if !strings.Contains(cssText, cssNeedle) {
			t.Fatalf("expected composer-ui.css to contain %q", cssNeedle)
		}
	}
}
