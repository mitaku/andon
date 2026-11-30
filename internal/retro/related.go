package retro

import (
	"slices"
	"strings"
)

// related は Andon の repo で、ある所を変えると同じ決まりを写した別の所も揃える組。andon retro apply が、直す先が Andon の
// パッケージ（target.kind: andon）のとき、paths に当たる組の写しを依頼書の直す先に並べる（docs/contract.md §21）。
// 振り返りの担当が paths に書き漏らしても、直す課題の担当が写しを知らずに直し始めないため。
// 組は AGENTS.md の決まりと、写しの側の注釈が「揃える」と言っているものだけ。
type related struct {
	// from は変える所。/ で終われば、その下と、/ を除いた名前のフォルダそのものに当たる。
	from string
	// to は揃える所と、何を写しているかの1語。
	to []relatedPath
}

type relatedPath struct {
	path string
	what string
}

var relatedTable = []related{
	// AGENTS.md「約束の正は schema/。schema を変えたら docs/contract.md と tests も直す」
	{"schema/", []relatedPath{{"docs/contract.md", "schema の形を写した約束の節"}, {"tests/schema.sh", "schema と約束の例を突き合わせる検査"}}},
	// AGENTS.md「kanban の issue.yaml・questions.yaml の形式を変えたら、同じ PR で internal/waiting の読み手も直す」
	{"schema/ledger/issue.v3.schema.json", []relatedPath{{"internal/waiting/waiting.go", "issue.yaml を kanban の CLI を通さずに読む andon waiting の読み手"}}},
	{"schema/ledger/questions.v3.schema.json", []relatedPath{{"internal/waiting/waiting.go", "questions.yaml を kanban の CLI を通さずに読む andon waiting の読み手"}}},
	// AGENTS.md「Go のバージョンは mise.toml（go.mod と揃える）」
	{"mise.toml", []relatedPath{{"go.mod", "Go のバージョンを揃える置き場"}}},
	{"go.mod", []relatedPath{{"mise.toml", "Go のバージョンの正"}}},
	// AGENTS.md「dispatcher の控えの項目を足す・消す・移すときは、cmd/kanban/dispatcherstate.go の写しと process/states/ も揃える」
	{"cmd/kanban/dispatcherstate.go", []relatedPath{{"process/states/", "dispatcher の控えの record と positions"}}},
	// AGENTS.md「settle の約束は … docs/dispatcher.md・docs/contract.md・process/states/human-merge.yaml … に写されている。settle を変えたら全部を揃え」
	{"process/states/human-merge.yaml", []relatedPath{{"docs/dispatcher.md", "settle の約束の写し"}, {"docs/contract.md", "settle の約束の写し"}}},
	// AGENTS.md「重い検査が打つ command や読むファイルを変えたら、表と docs/image.md の「手元は関係する検査だけ」を同じ PR で直す」
	{"tests/lib/scope.sh", []relatedPath{{"docs/image.md", "重い検査を選ぶ表の写し（手元は関係する検査だけ）"}}},
	// docs/contract.md §9 がフックの一覧と返すものを持ち、package/settings.json がフックを登録する
	{"package/hooks/", []relatedPath{{"docs/contract.md", "フックの一覧を持つ §9"}, {"package/settings.json", "フックを登録する置き場"}}},
	// AGENTS.md「andon の葉を足す・変えるときは internal/cli/leaves.go の表に載せ、docs/commands.md と補完を作り直す」
	{"internal/cli/leaves.go", []relatedPath{{"docs/commands.md", "コマンドの一覧"}, {"image/completions/andon", "コマンドの補完"}}},
	// image/Dockerfile の注釈「値を変えたらこのファイルも直す（tests/sshd-env.sh が見る）」
	{"image/Dockerfile", []relatedPath{{"image/sshd_config.d/andon.conf", "ENV を sshd のセッションへ写した設定"}}},
	// AGENTS.md「YAML を変えたら andon process render で docs/process/ を作り直す」
	{"process/", []relatedPath{{"docs/process/", "andon process render が作る写し"}}},
	// AGENTS.md「README を直すときは、同じ PR で README.md と README.ja.md の両方を直す」
	{"README.md", []relatedPath{{"README.ja.md", "文の正の日本語の README"}}},
	{"README.ja.md", []relatedPath{{"README.md", "英語の README"}}},
	// AGENTS.md「Chief Engineer の skill の骨格の正は docs/design.md §1.8」
	{"package/skills/chief-engineer/SKILL.md", []relatedPath{{"docs/design.md", "Chief Engineer の skill の骨格を持つ §1.8"}}},
}

// relatedOf は、Andon の直す先の paths に当たる組の写しのうち、paths に無いものを表の順に返す（同じ所は1回だけ）。
// Andon の直す先は、kind: andon と、同じ一覧の kind: andon が repo に書いた repo への kind: project の直し（Andon を開発する
// プロジェクトでは、Andon の repo のテストや AGENTS.md を kind: project で書くことがある）。ほかの案件の repo は Andon の決まりを持たないので返さない。
func relatedOf(t Target, andon []string) []relatedPath {
	if t.Kind != "andon" && (t.Repo == "" || !slices.Contains(andon, t.Repo)) {
		return nil
	}
	var out []relatedPath
	for _, r := range relatedTable {
		if !slices.ContainsFunc(t.Paths, func(p string) bool { return covers(r.from, p) }) {
			continue
		}
		for _, to := range r.to {
			if slices.ContainsFunc(t.Paths, func(p string) bool { return covers(to.path, p) || covers(p, to.path) }) ||
				slices.ContainsFunc(out, func(o relatedPath) bool { return o.path == to.path }) {
				continue
			}
			out = append(out, to)
		}
	}
	return out
}

// covers は、表の所 from が paths の1つ p に当たるか。from が / で終わればその下と、フォルダそのもの（末尾の / の有無を問わない）。
// andonRepos は、一覧の kind: andon のパターンが repo に書いた repo（重なりなし）。
func andonRepos(ps []Pattern) []string {
	var out []string
	for _, x := range ps {
		if x.Target.Kind == "andon" && x.Target.Repo != "" && !slices.Contains(out, x.Target.Repo) {
			out = append(out, x.Target.Repo)
		}
	}
	return out
}

func covers(from, p string) bool {
	p = strings.TrimPrefix(p, "./")
	if dir, ok := strings.CutSuffix(from, "/"); ok {
		return strings.TrimSuffix(p, "/") == dir || strings.HasPrefix(p, from)
	}
	return p == from
}
