package gate

import (
	"slices"
	"testing"
)

// gate は古い base を差し戻しの理由にしない（ADR-0086 決めたこと 3）。検査の置き場（CheckPlaces）の定義は残す
// （tests/adr-index.sh が読む）ので、置き場の判定と、前のバージョンが書いた古い base の記録の読みを見る。
// 古い base の PR を gate が通すことは tests/andon-gate.sh の 5c が gate を回して見る。
// 検証の skill の置き場（.claude/skills/verify-andon/**）は、地図を守る検査を軽くしたあとも検査の置き場に残す（ADR-0080 決めたこと 9）。

func TestCheckPlaceFiles(t *testing.T) {
	files := []File{
		{Path: "tests/run"}, {Path: ".github/workflows/go.yml"}, {Path: ".claude/skills/verify-andon/SKILL.md"},
		{Path: "docs/tests/a.md"}, {Path: "internal/gate/gate.go"}, {Path: ".github/CODEOWNERS"}, {Path: "internal/x_test.go"}, {Path: "x_test.go"},
		{Path: "internal/x_test.go.orig"}, {Path: "internal/testdata/a.json"},
		{Path: "lib/new.sh", PreviousPath: "tests/lib/old.sh"}, // 検査の置き場から出した rename も変わったうちに数える
		{Path: "tests/run"},
	}
	want := []string{"tests/run", ".github/workflows/go.yml", ".claude/skills/verify-andon/SKILL.md", "internal/x_test.go", "x_test.go", "tests/lib/old.sh"}
	if got := CheckPlaceFiles(RepoTable{}, files); !slices.Equal(got, want) {
		t.Fatalf("CheckPlaceFiles = %v, want %v", got, want)
	}
	if got := CheckPlaceFiles(RepoTable{StripPrefix: "app/"}, []File{{Path: "app/tests/x.sh"}, {Path: "tests/y.sh"}}); !slices.Equal(got, []string{"tests/x.sh", "tests/y.sh"}) {
		t.Fatalf("strip_prefix を外さない: %v", got)
	}
}

// tray の検査（Workers の検査・ブラウザの検査・端から端の検査と、その設定・検査の command を持つ package.json）は検査の置き場。
// tray のコードと bun.lock は置き場に入れない。
func TestTrayCheckPlaces(t *testing.T) {
	for _, p := range []string{"tray/test/list.test.ts", "tray/test/helpers.ts", "tray/browser/screens.spec.ts", "tray/scripts/e2e.mjs",
		"tray/scripts/image-check.mjs", "tray/vitest.config.ts", "tray/playwright.config.ts", "tray/package.json"} {
		if !IsCheckPlace(p) {
			t.Errorf("%s は tray の検査の置き場", p)
		}
	}
	for _, p := range []string{"tray/src/lib/list-api.ts", "tray/public/app.js", "tray/scripts/serve.mjs", "tray/scripts/deploy.mjs",
		"tray/bun.lock", "tray/web/main.tsx", "tray/README.md", "tray/testdata.ts", "tray/browser.ts"} {
		if IsCheckPlace(p) {
			t.Errorf("%s は tray の検査の置き場ではない", p)
		}
	}
}

// 前のバージョンの gate が書いた古い base の記録（3 つの向き）も、PR のコメントと印の外向けの文に読む（ADR-0040 決めたこと 7）。
func TestOldStaleBaseRecordsRead(t *testing.T) {
	for _, c := range []struct{ rec, want string }{
		{"base が古い: PR の分かれ目より後に既定ブランチで検査の置き場が変わった（tests/verify-andon.sh, tests/a.sh ほか 2 件）。既定ブランチへ rebase して checks を回し直す",
			"PR の元の既定ブランチが古く、その後に既定ブランチで検査が変わった（tests/verify-andon.sh, tests/a.sh ほか 2 件）。この PR の CI は今の検査を通っていないので、既定ブランチに rebase して CI を回し直す"},
		{"base が古い: PR が検査の置き場を変えた（tests/x.sh）のに、PR の分かれ目より後に既定ブランチが 3 commit 進んだ。既定ブランチへ rebase して checks を回し直す",
			"この PR は検査を変えた（tests/x.sh）が、PR の元の既定ブランチより後に既定ブランチが 3 commit 進んだ。この PR の CI はその変更を通っていないので、既定ブランチに rebase して CI を回し直す"},
		{"base が古い: PR の分かれ目より後の既定ブランチの変更が多く、検査の置き場が変わったか読み切れない。既定ブランチへ rebase して checks を回し直す",
			"PR の元の既定ブランチが古く、その後の変更が多くて検査が変わったか確かめられない。既定ブランチに rebase して CI を回し直す"},
	} {
		if got := outsideReason(c.rec); got != c.want {
			t.Errorf("古い記録 %q の外向けの文 = %q, want %q", c.rec, got, c.want)
		}
	}
}
