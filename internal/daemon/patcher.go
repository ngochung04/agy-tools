package daemon

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

const SidebarUnpinnedLimit = 6

var (
	pinnedQuotaRe = regexp.MustCompile(`Math\.max\(\s*0\s*,\s*(\d+)\s*-\s*([A-Za-z_$][\w$]*)\.pinnedIds\.length\s*\)`)
	// Note: Go regexp (RE2) does not support backreferences, so we match and validate matching var names in Go.
	sidebarReturnRe     = regexp.MustCompile(`if\(([A-Za-z_$][\w$]*)\)for\(;([A-Za-z_$][\w$]*)\.length>0&&([A-Za-z_$][\w$]*)\[([A-Za-z_$][\w$]*)\.length-1\]\.type==="spacer";\)([A-Za-z_$][\w$]*)\.pop\(\);return ([A-Za-z_$][\w$]*)\}`)
	standaloneHeadRe    = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\.id==="standalone"`)
	standaloneForEachRe = regexp.MustCompile(`([A-Za-z_$][\w$]*)\.items\.forEach\(([A-Za-z_$][\w$]*)=>\{([A-Za-z_$][\w$]*)\.push\(\{type:"row",id:([A-Za-z_$][\w$]*)\.cascadeId,cascadeId:([A-Za-z_$][\w$]*)\.cascadeId,isIndented:!1,groupId:([A-Za-z_$][\w$]*)\.id\}\)\}\)`)
	pagVarRe            = regexp.MustCompile(`onlyShowFirstFewConvos:([A-Za-z_$][\w$]*)`)
)

func PatchSidebarPinnedQuota(source string, unpinnedLimit int) (string, int) {
	if source == "" {
		return source, 0
	}
	if unpinnedLimit <= 0 {
		unpinnedLimit = SidebarUnpinnedLimit
	}
	count := 0
	rep := fmt.Sprintf("%d", unpinnedLimit)
	patched := pinnedQuotaRe.ReplaceAllStringFunc(source, func(_ string) string {
		count++
		return rep
	})
	return patched, count
}

func PatchSidebarFilterHook(source string, initialHiddenProjectIDs []string) (string, int) {
	if source == "" {
		return source, 0
	}
	locs := sidebarReturnRe.FindAllStringSubmatchIndex(source, -1)
	if len(locs) == 0 {
		return source, 0
	}

	var b strings.Builder
	b.Grow(len(source) + 1024)
	last := 0
	count := 0
	for _, m := range locs {
		flagVar := source[m[2]:m[3]]
		a1 := source[m[4]:m[5]]
		a2 := source[m[6]:m[7]]
		a3 := source[m[8]:m[9]]
		a4 := source[m[10]:m[11]]
		a5 := source[m[12]:m[13]]
		if a1 != a2 || a1 != a3 || a1 != a4 || a1 != a5 {
			continue
		}
		b.WriteString(source[last:m[0]])
		fmt.Fprintf(
			&b,
			`if(%s)for(;%s.length>0&&%s[%s.length-1].type==="spacer";)%s.pop();return(typeof window!=="undefined"&&window.__agyFilterSidebarItems)?window.__agyFilterSidebarItems(%s):%s}`,
			flagVar, a1, a1, a1, a1, a1, a1,
		)
		last = m[1]
		count++
	}
	if count == 0 {
		return source, 0
	}
	b.WriteString(source[last:])

	if initialHiddenProjectIDs == nil {
		initialHiddenProjectIDs = []string{}
	}
	initJSON, _ := json.Marshal(initialHiddenProjectIDs)
	prelude := `;(function(){if(typeof window==="undefined")return;` +
		`window.__agyHiddenProjects=new Set(` + string(initJSON) + `);` +
		`window.__agyFilterSidebarItems=function(items){` +
		`var h=window.__agyHiddenProjects;` +
		`if(!Array.isArray(items)||!h||!h.size)return items;` +
		`var out=[];` +
		`for(var i=0;i<items.length;i++){` +
		`var it=items[i];if(!it)continue;` +
		`var key=it.type==="header"&&typeof it.id==="string"&&it.id.startsWith("header-")?it.id.slice(7)` +
		`:it.type==="spacer"&&typeof it.id==="string"&&it.id.startsWith("spacer-")?it.id.slice(7)` +
		`:(it.folderId||it.groupId||null);` +
		`if(key&&h.has(key))continue;` +
		`if(it.type==="spacer"&&(out.length===0||out[out.length-1].type==="spacer"))continue;` +
		`out.push(it);` +
		`}` +
		`while(out.length>0&&out[out.length-1].type==="spacer")out.pop();` +
		`return out;};})();` + "\n"

	return prelude + b.String(), count
}

func PatchStandaloneShowMore(source string, limit int) (string, int) {
	if source == "" {
		return source, 0
	}
	if limit <= 0 {
		limit = SidebarUnpinnedLimit
	}
	heads := standaloneHeadRe.FindAllStringSubmatchIndex(source, -1)
	if len(heads) == 0 {
		return source, 0
	}

	var b strings.Builder
	b.Grow(len(source) + 512)
	last := 0
	count := 0

	for _, h := range heads {
		if h[0] < last {
			continue
		}
		grpVar := source[h[2]:h[3]]
		winEnd := min(len(source), h[1]+800)
		window := source[h[1]:winEnd]

		fm := standaloneForEachRe.FindStringSubmatchIndex(window)
		if fm == nil {
			continue
		}
		g1 := window[fm[2]:fm[3]]
		itemVar := window[fm[4]:fm[5]]
		arrVar := window[fm[6]:fm[7]]
		i1 := window[fm[8]:fm[9]]
		i2 := window[fm[10]:fm[11]]
		g2 := window[fm[12]:fm[13]]
		if g1 != grpVar || g2 != grpVar || i1 != itemVar || i2 != itemVar {
			continue
		}
		// Ensure the forEach sits immediately after ':' in the standalone ternary
		if fm[0] == 0 || window[fm[0]-1] != ':' {
			continue
		}

		ctxStart := max(0, h[0]-8000)
		pagMatch := pagVarRe.FindStringSubmatch(source[ctxStart:h[0]])
		if pagMatch == nil {
			continue
		}
		pagVar := pagMatch[1]

		absStart := h[1] + fm[0]
		absEnd := h[1] + fm[1]

		b.WriteString(source[last:absStart])
		fmt.Fprintf(
			&b,
			`(function(){var _c=%s[%s.id]??!0,_l=%d,_s=_c?%s.items.slice(0,_l):%s.items;`+
				`_s.forEach(%s=>{%s.push({type:"row",id:%s.cascadeId,cascadeId:%s.cascadeId,isIndented:!1,groupId:%s.id})});`+
				`if(%s.items.length>_l)%s.push({type:"show-more",id:`+"`show-more-${%s.id}`"+`,label:_c?`+"`Show ${%s.items.length-_l} More`"+`:"Show Less",groupId:%s.id,isIndented:!1});})()`,
			pagVar, grpVar, limit, grpVar, grpVar,
			itemVar, arrVar, itemVar, itemVar, grpVar,
			grpVar, arrVar, grpVar, grpVar, grpVar,
		)
		last = absEnd
		count++
	}
	if count == 0 {
		return source, 0
	}
	b.WriteString(source[last:])
	return b.String(), count
}

type PatchOptions struct {
	PinnedQuota             bool
	UnpinnedLimit           int
	HideMissingProjects     bool
	StandaloneShowMore      bool
	InitialHiddenProjectIDs []string
}

func PatchMainJSBundle(source string, opts PatchOptions) (string, int) {
	current := source
	total := 0
	if opts.PinnedQuota {
		p, n := PatchSidebarPinnedQuota(current, opts.UnpinnedLimit)
		current = p
		total += n
	}
	if opts.StandaloneShowMore {
		p, n := PatchStandaloneShowMore(current, opts.UnpinnedLimit)
		current = p
		total += n
	}
	if opts.HideMissingProjects {
		p, n := PatchSidebarFilterHook(current, opts.InitialHiddenProjectIDs)
		current = p
		total += n
	}
	if total > 0 {
		marker := `;(function(){if(typeof window!=="undefined")window.__agyMainPatched=true;})();` + "\n"
		current = marker + current
	}
	return current, total
}
