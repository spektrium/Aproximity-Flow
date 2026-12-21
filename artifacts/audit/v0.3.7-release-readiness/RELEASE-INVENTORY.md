# Проверенный состав build-only

GitHub Actions [run 50688790445](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445). Merge candidate `7169c913881af14631c9a7ed2fda57ad632e3998` для HEAD `ee6bc88658c82f574dc6312f87ade2e8400fbbaa`. Этот инвентарь описывает конкретные сборки PR. После merge будут другие метаданные и digest.

Данные получены из release-manifest.json и SHA256SUMS внутри артефактов Actions. Набор имён сверен с required_names в scripts/github/inventory.py. Хеши 30 файлов сверены между описаниями, хеш manifest рассчитан из файла. Файлы и OCI проверяются в заданиях native. SHA256SUMS не содержит сам себя, его хеш вычислен отдельно.

## 0.3.7-rc.1 · testing

Сервер, runner и CLI 0.3.7-rc.1. Схема 33, protocol 2, ABI 1–3. [Manifest](inventory/0.3.7-rc.1/release-manifest.json) и [контрольные суммы](inventory/0.3.7-rc.1/SHA256SUMS).

Архив Actions [verified-release](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/artifacts/17390839377) · 223382925 B · `sha256:3d882ac210df8985b9d6c3cd52a0d439282e89979cdff217a8d2e40d73f147e7`. Срок хранения 30 дней. В архиве также есть OCI tar, manifests и протокол установки. Эти служебные файлы не входят в 32 публичных assets.

Образ GHCR | Digest
---|---
`ghcr.io/spektrium/aproximity-flow/server:0.3.7-rc.1` | `sha256:16e82ed990136b8accb7ab21f6a1aa8dfd7a8c9885b8676ba01c75def1d8c097`
↳ linux/amd64 | `sha256:fdd113cb55a2e663fba2ab5dfc674b0c4e234921805ddf73711b4b33c6a44e08`
↳ linux/arm64 | `sha256:cbba877a1ea2dcc5e58e30b11a8e0c5262ead29bbc213c408d5473b977a3f0f2`
`ghcr.io/spektrium/aproximity-flow/runner:0.3.7-rc.1` | `sha256:e640f298ac7c51a6cdd7e434995adf1c0ba40b7f46228dda0b78902a673be220`
↳ linux/amd64 | `sha256:640ceb13fe41f5caa48125201204eeb171c26d8f0c62e6649f9378e3d1815887`
↳ linux/arm64 | `sha256:1c219b67e52cf41771048b4c610db19739a9d2c39a22173134e48f34c2d26e9f`
`ghcr.io/spektrium/aproximity-flow/docs:0.3.7-rc.1` | `sha256:5ec5b66e4f4caa40db8e636257b46114f61e80da870c74e8d22601d3ace98063`
↳ linux/amd64 | `sha256:805a90c7131b7b66da598df00a4c5892c8890b622ea2ff88df6db4463fec3830`
↳ linux/arm64 | `sha256:f10df2cb80ebade25b642ff4ee0b74400f4f39792173f966afd97c181e91d726`

Файл | SHA-256
---|---
`LICENSE` | `0d96a4ff68ad6d4b6f1f30f713b18d5184912ba8dd389f86aa7710db079abcb0`
`SHA256SUMS` | `d5a786d1f416912a9f216948cbaa70268692d7d04b41e95bfb8eff969d7b0a94`
`THIRD_PARTY_NOTICES.md` | `bf6eea136aec416d5d559cffacd2d77e06f2297b748e63c8ad6f9dacc577a07e`
`VERIFY.md` | `988abce454361643d1f32a80939b09bdf15a26e6c4bd3ba4e8d5a16c8bd20a5c`
`aproximity-flow-0.3.7-rc.1-source.tar.gz` | `3ba2f478f6e7cd87bc54931ee75239931753964561da5817ef2d3c483dee0e05`
`aproximity-runner_0.3.7-rc.1_amd64.deb` | `f4c8fde4b54da1f0f1888065454fa4029ec7433e252e7bf83617a565f955858d`
`aproximity-runner_0.3.7-rc.1_arm64.deb` | `5ab2daab0e582f80412f960dd34f60138f2ba8d98a27ee54c17d81434f9d8a93`
`aproximity-runner_0.3.7-rc.1_linux_amd64.tar.gz` | `1288e966eb3dc2335895b0032022cc263518bd0206c15e26f0e96f1e3fc66cf6`
`aproximity-runner_0.3.7-rc.1_linux_arm64.tar.gz` | `56ed65727e0d74f47ab893387140f9f9a1528f25b36dfb4879ce02a4f5442f1c`
`build-statement.json` | `6d02bcdd0850f1ba9a41bc86c491b830316ad34bf5f34dcc57d44a55445d1ed8`
`compose.runner.yml` | `a96179e3efe16912434aae8eed797c4e0289c3177c67d6f35a822a9203d4b0f4`
`compose.yml` | `d0a67c060bfa2107669fe886dd7f0786e6d23476d610b23e302b688ed68e77c6`
`docs-0.3.7-rc.1.tar.gz` | `d83d5b81a9c1c9252697acd63e1f580611d41c1c0d5b96ea040d9136f09879e0`
`env.example` | `381823e73d12719bb226175e145644a9e8b089357d812b47f83b1c0b13f71f59`
`flow_0.3.7-rc.1_linux_amd64.tar.gz` | `b48bbf5637db048213f251a0fb34c4c12e34879a92b28ef6f9e48387e6517510`
`flow_0.3.7-rc.1_linux_arm64.tar.gz` | `4a8bf523c7709b3223760d773f403a4ce0acd56820239a0b3c8e4a468d37241e`
`release-manifest.json` | `1062c79ec72fa817995be218003c4aef9a4c5cf91337bfaa9f084c3cc5514ede`
`release-notes.md` | `ee475ecd40152fcaeb6a3342d78816c5dbfcac93a7feddabe2e62ce479fd82fb`
`sbom-aproximity-runner-deb-amd64.spdx.json` | `d63eda207927a7dca1f690138db7625f1c268557f21a1111944dc507249321e5`
`sbom-aproximity-runner-deb-arm64.spdx.json` | `36e38ab171f95d0cc288e7edfb98958e774ad98013b04ce342b3941f30f36aee`
`sbom-aproximity-runner-linux-amd64.spdx.json` | `e556d0d825e7206c07a96e8c919a62a26d568b690a2a5350825344e0dac2889c`
`sbom-aproximity-runner-linux-arm64.spdx.json` | `dfaaf96bce07b4489f9e9f18dd77db008f3cceea6e14b41c6ce182bce256d6e4`
`sbom-docs-linux-amd64.spdx.json` | `a6f0a549e72c95e6378bdae1a9287ad157c489fba1cee070f75fe0ad4aee5095`
`sbom-docs-linux-arm64.spdx.json` | `9d7c6757bd1bef861bd06374caad64aba946838c342bdde4a80e4476ca7c147d`
`sbom-flow-linux-amd64.spdx.json` | `d454052b234da2023d7f6070cc9f1b4db3440e2bc20654d6eff3b97666158864`
`sbom-flow-linux-arm64.spdx.json` | `68fd8e10de257158c0c04d680aa4cd2126b98ee6b550c34703d1d04145d3d44e`
`sbom-runner-linux-amd64.spdx.json` | `6bb4833df9752aa633dc6fa66743ee4fe34a8802af7d4da8e657d2298c23b08e`
`sbom-runner-linux-arm64.spdx.json` | `0a99752cd35f765203b042ce41d11eaad84fcf1361889fa24b8bb56a51c11ebb`
`sbom-server-linux-amd64.spdx.json` | `0ea618b00c2b2745372e0b952e724517b12fbe0fafde5ff0a4ae24eb2fb97f61`
`sbom-server-linux-arm64.spdx.json` | `908f160fe4b629736ff2f2639aae5fef22df0f740b9a300f1a2c67bad0b5a569`
`sbom.spdx.json` | `332e059330ba92ba6068a89eab6d12c78015ad98641bec301e37454fd48b68a8`
`third-party-licenses.tar.gz` | `0ca1a1f94c499aaa438dbf275ac401a8a8ca462311b9adb7a5c132cb0a187e7f`

Trivy, артефакт 17391702604. Двенадцать JSON для шести образов с фильтром и без фильтра ignore-unfixed. Количество записей HIGH/CRITICAL суммарно по отчётам — 0.

## 0.3.7 · stable

Сервер, runner и CLI 0.3.7. Схема 33, protocol 2, ABI 1–3. [Manifest](inventory/0.3.7/release-manifest.json) и [контрольные суммы](inventory/0.3.7/SHA256SUMS).

Архив Actions [stable-verified-release](https://github.com/spektrium/Aproximity-Flow/actions/runs/50688790445/artifacts/17390684755) · 223366321 B · `sha256:f4ec7f934dd6c4077871f1d6c96fd643d5a433f517ecb1b3f88ceecf19401b2f`. Срок хранения 30 дней. В архиве также есть OCI tar, manifests и протокол установки. Эти служебные файлы не входят в 32 публичных assets.

Образ GHCR | Digest
---|---
`ghcr.io/spektrium/aproximity-flow/server:0.3.7` | `sha256:4c78bd4d48d5fe37a3b849993dae898bc67fca3e507c5fc0d7922ab56b535f0f`
↳ linux/amd64 | `sha256:3b7625a4b9dcfc1ab4ab4288d12e25e1ba15af015864a2717ada10ec1f72efd5`
↳ linux/arm64 | `sha256:3f7c724716d694a76d9c7629bb53db6b278ee1cbe4e83945fe213a527c796055`
`ghcr.io/spektrium/aproximity-flow/runner:0.3.7` | `sha256:b034183ebca704381ca1222f513bdfa1eafd1dba5b3c9edaadcffebbc667b168`
↳ linux/amd64 | `sha256:f3af1674190c220b3e5c6b351173b203e7658c35f5f74d4b98502d89ef873126`
↳ linux/arm64 | `sha256:0da4e0ca027c2c3effdd826390e2f1f94d9642fdc3e600939343cefa583b33af`
`ghcr.io/spektrium/aproximity-flow/docs:0.3.7` | `sha256:39cfd91fdf7ddef2ec008ebc4b9b4ea24fe477a47b3df24254cfc627664ada40`
↳ linux/amd64 | `sha256:2c4ffd6612d61c002b8b430cae292500d8824d6d3bc93a88eecec045f1ecaf66`
↳ linux/arm64 | `sha256:364d721a1c7a23f706319d922ddb7f46e99209fd0e5a70f3ebcd4d4ff5ccb7a9`

Файл | SHA-256
---|---
`LICENSE` | `0d96a4ff68ad6d4b6f1f30f713b18d5184912ba8dd389f86aa7710db079abcb0`
`SHA256SUMS` | `c314f3e242b37d7a6cbdb4770c0854f2368290e5c2b36f30588bb7b7a06f4e5c`
`THIRD_PARTY_NOTICES.md` | `bf6eea136aec416d5d559cffacd2d77e06f2297b748e63c8ad6f9dacc577a07e`
`VERIFY.md` | `988abce454361643d1f32a80939b09bdf15a26e6c4bd3ba4e8d5a16c8bd20a5c`
`aproximity-flow-0.3.7-source.tar.gz` | `9a952751de915cea5b541db189387c0b27ff21c5737e41cc4eddefb5275c365a`
`aproximity-runner_0.3.7_amd64.deb` | `1e3dff246a335cfeed450a9ab07d23a2346227b8927a9fcdd27cb2ecd32d366b`
`aproximity-runner_0.3.7_arm64.deb` | `7b8b320ba998649361cccf03228d37247981f02187f8b90098b9cebf65f3bdc6`
`aproximity-runner_0.3.7_linux_amd64.tar.gz` | `f46d2811471e21085e48c9ab2f8ce00886fd73b79fad84865afbbcff8f153481`
`aproximity-runner_0.3.7_linux_arm64.tar.gz` | `331ee91bdc7db4cf20bd52c30e76c5967ae1acc176bdeccdf1698fc04111f0f8`
`build-statement.json` | `f61c1398d8687bc7f687cf76c44d2b85e89affc8b924ef492c64e9790d24ed30`
`compose.runner.yml` | `a96179e3efe16912434aae8eed797c4e0289c3177c67d6f35a822a9203d4b0f4`
`compose.yml` | `d0a67c060bfa2107669fe886dd7f0786e6d23476d610b23e302b688ed68e77c6`
`docs-0.3.7.tar.gz` | `d83d5b81a9c1c9252697acd63e1f580611d41c1c0d5b96ea040d9136f09879e0`
`env.example` | `c0554f45feeaaf199ddbb5ebea5e5f22e27df4b1f654520ccf0e59f787bc5ea3`
`flow_0.3.7_linux_amd64.tar.gz` | `0db7aa22d3891d8b14fe6005cc30ac251f135b48afb0354ce95c253b71f92e52`
`flow_0.3.7_linux_arm64.tar.gz` | `cf74f4e659e2b3546bd8dde486ce4a84ea93d3b1ad2599095ee120745db3c396`
`release-manifest.json` | `b522be0de65763ba95c47d6c4b7fc81b4d2812e878ea9f64a4d58cbfb45ff358`
`release-notes.md` | `8492a97b839471a46d9a1f7467cc2e3a31dc0f2f92ee120690b5b0df3bbc0052`
`sbom-aproximity-runner-deb-amd64.spdx.json` | `b0c73f42365f73cb36d0f949d2f6c9f07d41c698a47928197f73a9b7c585f8da`
`sbom-aproximity-runner-deb-arm64.spdx.json` | `bc146285dded549cc753e14937a1a3e1083b8b0f114689a05aa9162100c60540`
`sbom-aproximity-runner-linux-amd64.spdx.json` | `ecb5534ecaf310e2d92c4846f004f6fa7e15953cc1bf1939d12be970a372d741`
`sbom-aproximity-runner-linux-arm64.spdx.json` | `d16c53de316ac4e3971a155415fe074a51002fcf0db7a4a5e0c6f9118e59ebf7`
`sbom-docs-linux-amd64.spdx.json` | `cd553452c5f5cafaa5b52a899eeb2bca466d8bd96272627634e47538d573c75b`
`sbom-docs-linux-arm64.spdx.json` | `58936528445dce668f08e59ed10fada9754d89dc4e81925ef13e6edeb2f49469`
`sbom-flow-linux-amd64.spdx.json` | `a53622b0ac3fd1ad358138f3b62a2201f40a9d69dac48b54b7ab9f1e78a8c3b9`
`sbom-flow-linux-arm64.spdx.json` | `82d53772027a7ed3fbde9002646f5c4763a840596f60fe7283437a802f91ac3a`
`sbom-runner-linux-amd64.spdx.json` | `5046dfb02b87a677a86472b556da0210f847b970f058742cea8b5a5bd5696b56`
`sbom-runner-linux-arm64.spdx.json` | `79939c35000739c6875136b88d6a5e88a8475295a880cd363994ac40d1e5b58e`
`sbom-server-linux-amd64.spdx.json` | `68ab32fa19a879d8c65692f0b73fc82d4cd05dd122fa7a513205054c27ab4433`
`sbom-server-linux-arm64.spdx.json` | `332c7f412e5a218aeeb91d4a6312a314c96efa9319760c6e5defc35601625a6a`
`sbom.spdx.json` | `4eb1720d368b57cc96653db5f47928287e1eb5db1807b39ff8eb7a5a82096bb6`
`third-party-licenses.tar.gz` | `0ca1a1f94c499aaa438dbf275ac401a8a8ca462311b9adb7a5c132cb0a187e7f`

Trivy, артефакт 17390974151. Двенадцать JSON для шести образов с фильтром и без фильтра ignore-unfixed. Количество записей HIGH/CRITICAL суммарно по отчётам — 0.
