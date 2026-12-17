# release の job は、GHCR への push が落ちたら同じ image の push を打ち直す

- 日付: 2026-12-17
- 出典: `.github/workflows/tests.yml` の job release の段「Push tested image to GHCR」。v0.0.20 のタグの release が 2 回続けて `unknown blob` で落ちたことへの直し

release の job は、検査を通した image を GHCR へ `docker push` するとき、落ちたら同じ image の push を間を置いて打ち直す（3 回まで。間は 20 秒・40 秒）。

`unknown blob` は GHCR の返す文ではない。docker の client（`github.com/docker/distribution` v2.8.3 の `registry/client/blob_writer.go` の `Commit`）は、blob の upload を PUT で終えたすぐあとに、同じ blob を HEAD で確かめる（`registry/client/repository.go` の `blobStatter.Stat`）。この文は、その HEAD に 404 が返ったときに出る。GHCR が上げたばかりの blob をまだ返さないと落ちる。docker（moby v28.0.4 の `distribution/errors.go` の `retryOnError`）は、この落ち方を自分では打ち直さない。v0.0.19 から v0.0.20 までに、workflow・`image/`・runner の image・docker のバージョンは変わっていない。

打ち直すと、確かめが通った層は「Layer already exists」で飛ぶ。docker は、確かめが通った層の digest だけを覚える（moby v28.0.4 の `distribution/push_v2.go` の `uploadUsingSession`）ため、落ちた層は同じ digest でもう一度上げ、もう一度確かめる。GHCR が同じ digest の前の upload を返すようになっていれば通る。upload ごとに同じだけ遅れるなら、3 回とも落ちうる。その場合は、タグの手順で release の失敗として見える。

落ちた job を回し直すと image を焼き直すので、base の層のほかは digest が新しくなり、上げる量が打ち直しより多い。
