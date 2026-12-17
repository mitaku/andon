# release の job は、GHCR への push が落ちたら同じ image の push を打ち直す

- 日付: 2026-12-17
- 出典: `.github/workflows/tests.yml` の job release の段「Push tested image to GHCR」。v0.0.20 のタグの release が 2 回続けて `unknown blob` で落ちたことへの直し

release の job は、検査を通した image を GHCR へ `docker push` するとき、落ちたら同じ image の push を間を置いて打ち直す（3 回まで。間は 20 秒・40 秒）。

`unknown blob` は GHCR の返す文でなく、docker の client（`github.com/docker/distribution` v2.8.3 の `registry/client/blob_writer.go` の `Commit`）が、層の upload を PUT で終えたすぐあとに同じ層を HEAD で確かめ、404 が返ったときに出す文である。GHCR が上げたばかりの層をまだ返さないと落ちる。v0.0.19 から v0.0.20 までに workflow・`image/`・runner の image・docker のバージョンは変わっていない。

落ちた job を回し直すと、image を焼き直して層の digest が全部新しくなり、同じ確かめで落ちうる。同じ job の中で同じ image を打ち直せば、上げ終えた層は「Layer already exists」になり、確かめで落ちた層も上がっていれば通る。
