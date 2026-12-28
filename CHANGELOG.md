# Changelog

All notable changes to `grx` are documented in this file.

The format is based on [Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Published versions use section titles that match
[release-please](https://github.com/googleapis/release-please) (emoji-prefixed
headings such as **`### ✨ Added`**, **`### 🐛 Fixed`**, **`### 📚 Documentation`**, … —
see **`release-please-config.json`**). This file **`CHANGELOG.md`** is the changelog; browse it **[on GitHub](https://github.com/grx-gql/grx/blob/main/CHANGELOG.md)** (the docs site no longer duplicates it).

## [0.10.1](https://github.com/grx-gql/grx/compare/v0.10.0...v0.10.1) (2026-12-28)


### ⚡ Performance

* **exec:** reduce field hook overhead and reflection allocations ([#261](https://github.com/grx-gql/grx/issues/261)) ([22b1873](https://github.com/grx-gql/grx/commit/22b1873aeb299507f52613f0f987f553b111f289))

## [0.10.0](https://github.com/grx-gql/grx/compare/v0.9.3...v0.10.0) (2026-12-25)


### ✨ Added

* add opt-in validation suggestion hiding ([#169](https://github.com/grx-gql/grx/issues/169)) ([799c7de](https://github.com/grx-gql/grx/commit/799c7de00da98f4b30d9edfde81ed0e896f4b94e))


### 🐛 Fixed

* **core:** encode HTTP responses before committing the status ([#167](https://github.com/grx-gql/grx/issues/167)) ([d06e5dd](https://github.com/grx-gql/grx/commit/d06e5dd1dccb7c7ea3a0f2910d247e93ee4adc02))
* **deps:** update CORS test compression dependency to v1.20.2 ([#186](https://github.com/grx-gql/grx/issues/186)) ([a418c35](https://github.com/grx-gql/grx/commit/a418c35c42f598603fb48304c1e6bf0a63c4ebe2))
* **deps:** update CORS test networking dependencies ([#187](https://github.com/grx-gql/grx/issues/187)) ([b24f834](https://github.com/grx-gql/grx/commit/b24f834515b122f9ca315ac50521de032de7dacf))
* **deps:** update fasthttp in the CORS integration tests ([#188](https://github.com/grx-gql/grx/issues/188)) ([d1b6eaf](https://github.com/grx-gql/grx/commit/d1b6eaf190e9392e815e335e048aaa8ff800cd2d))
* **exec:** accept named numeric defaults during input coercion ([#189](https://github.com/grx-gql/grx/issues/189)) ([e343078](https://github.com/grx-gql/grx/commit/e3430784eea6be7613346a3d024a303c26638ea5))
* **exec:** honor explicit SDL operation roots across schema extensions ([#199](https://github.com/grx-gql/grx/issues/199)) ([0a3a7ca](https://github.com/grx-gql/grx/commit/0a3a7ca7a3f841af595dd054580ae0cc563d8ac2))
* **exec:** preserve deprecated interface fields in SDL metadata ([#200](https://github.com/grx-gql/grx/issues/200)) ([8668bd3](https://github.com/grx-gql/grx/commit/8668bd3ff5a495adf941cc5abfb76d6f9b3e472f))
* **exec:** stop canceled requests before query preparation ([#179](https://github.com/grx-gql/grx/issues/179)) ([a37e2eb](https://github.com/grx-gql/grx/commit/a37e2eb97dcf309e4943fc7aff718a9242fac7bf))
* **exec:** stop canceled subscription setup before dispatch ([#177](https://github.com/grx-gql/grx/issues/177)) ([2f183a4](https://github.com/grx-gql/grx/commit/2f183a4e8ecd7e8ed894801dd831fe124a5e5964))
* **exec:** strip common indentation from short blank block lines ([#195](https://github.com/grx-gql/grx/issues/195)) ([cea965e](https://github.com/grx-gql/grx/commit/cea965e86d087fb9bc5f79fa2aa28a8121301522))
* **exec:** validate SDL defaults after resolving input types ([#133](https://github.com/grx-gql/grx/issues/133)) ([e1ac759](https://github.com/grx-gql/grx/commit/e1ac7591fb02b5a33fc011e22f9ea27b9fc6c5c7))
* **observability:** isolate request state per plugin instance ([#245](https://github.com/grx-gql/grx/issues/245)) ([5c20a66](https://github.com/grx-gql/grx/commit/5c20a6681d20d032311efe52536ae19f0a352917))
* **schema:** validate custom scalar results before binding ([#190](https://github.com/grx-gql/grx/issues/190)) ([1ab88e2](https://github.com/grx-gql/grx/commit/1ab88e2126b3c9e43168c62985d2537e08b15de9))
* **sse:** stop and cancel subscriptions on stream write failures ([#161](https://github.com/grx-gql/grx/issues/161)) ([d89840e](https://github.com/grx-gql/grx/commit/d89840e67b32b136bdcfb6d9183ea99fd86faf12))
* **websocket:** bound close reasons without splitting UTF-8 characters ([#207](https://github.com/grx-gql/grx/issues/207)) ([ba7f49a](https://github.com/grx-gql/grx/commit/ba7f49a7c71d5e9d59803ecd0e8c3937e6fb42c5))
* **websocket:** end the session when a frame write fails ([#213](https://github.com/grx-gql/grx/issues/213)) ([6788629](https://github.com/grx-gql/grx/commit/6788629fb64f933339a88f09485ba6074a1c3ef8))
* **websocket:** keep the close frame last across concurrent writes ([#217](https://github.com/grx-gql/grx/issues/217)) ([fba4e71](https://github.com/grx-gql/grx/commit/fba4e716b8673e741704c278817e9f84544c7f02))
* **websocket:** stop dispatching after a subscription closes the session ([#215](https://github.com/grx-gql/grx/issues/215)) ([df0bd8b](https://github.com/grx-gql/grx/commit/df0bd8bb3f33f961fbf7de6d56615309b925e983))


### ⚡ Performance

* **exec:** bound escaped string allocations to the current literal ([#196](https://github.com/grx-gql/grx/issues/196)) ([287479a](https://github.com/grx-gql/grx/commit/287479a7fe50d6fc6f66fd88ba4ddb740839dd34))
* **http:** decode GraphQL batches directly into operation structs ([#165](https://github.com/grx-gql/grx/issues/165)) ([4794f0d](https://github.com/grx-gql/grx/commit/4794f0d5c309258537ed8838f3ef040fab63f02d))
* **websocket:** eliminate allocations during dispatcher cleanup ([#225](https://github.com/grx-gql/grx/issues/225)) ([269d474](https://github.com/grx-gql/grx/commit/269d474c1d4341f2a84949648cb23502337eac9d))

## [0.9.3](https://github.com/grx-gql/grx/compare/v0.9.2...v0.9.3) (2026-12-24)


### 🐛 Fixed

* **client:** reject empty GraphQL responses from HTTP endpoints ([#163](https://github.com/grx-gql/grx/issues/163)) ([70d4a47](https://github.com/grx-gql/grx/commit/70d4a474da64a0e6b43ce040b92646a64d84f39d))
* **core:** preserve null data and empty items in incremental patches ([#162](https://github.com/grx-gql/grx/issues/162)) ([1f53c18](https://github.com/grx-gql/grx/commit/1f53c18abdce22a2a8719532861bdf8ce2371342))
* **exec:** discard deferred work under null initial results ([#153](https://github.com/grx-gql/grx/issues/153)) ([1759f47](https://github.com/grx-gql/grx/commit/1759f47624ccf93e3632e420be4f3395a6353c4f))
* **exec:** enforce non-null lists for typed nil stream results ([#156](https://github.com/grx-gql/grx/issues/156)) ([4c978d5](https://github.com/grx-gql/grx/commit/4c978d57efc0ea5f055f50e61a1f15adb4697312))
* **exec:** ignore excluded branches during incremental negotiation ([#155](https://github.com/grx-gql/grx/issues/155)) ([0261ee0](https://github.com/grx-gql/grx/commit/0261ee0617136849cbb32df92d6a82f79dc32c0d))
* **exec:** preserve singleton list defaults in introspection ([#140](https://github.com/grx-gql/grx/issues/140)) ([4043dca](https://github.com/grx-gql/grx/commit/4043dca622f0cc30c6a517906d2c1ec9bff3f804))
* **exec:** propagate non-null subscription errors to the event root ([#159](https://github.com/grx-gql/grx/issues/159)) ([c679789](https://github.com/grx-gql/grx/commit/c679789b81cb158c18c06c759ae767453ca5034f))
* **exec:** reject non-finite float32 inputs and results ([#147](https://github.com/grx-gql/grx/issues/147)) ([2da4420](https://github.com/grx-gql/grx/commit/2da44206be50ff1e4b5d08f266968b42800723bf))
* **exec:** reject send-only subscription sources before streaming ([#160](https://github.com/grx-gql/grx/issues/160)) ([d9a692d](https://github.com/grx-gql/grx/commit/d9a692d485552228369cc58f720deb85370b100c))
* **exec:** release request references before pooling path buffers ([#154](https://github.com/grx-gql/grx/issues/154)) ([78ff5dd](https://github.com/grx-gql/grx/commit/78ff5dddba7cb6c7921a8b134d63a8b8aa18f851))
* **exec:** report validation errors at their definitions ([#181](https://github.com/grx-gql/grx/issues/181)) ([0e88c95](https://github.com/grx-gql/grx/commit/0e88c959c4191d815fdbf06f6a29425ea9ea2e0e))
* **exec:** require constant arguments on variable definition directives ([#198](https://github.com/grx-gql/grx/issues/198)) ([7fd41e7](https://github.com/grx-gql/grx/commit/7fd41e7d912b2c4507580f9ca6ce6a9d64762c88))
* **exec:** serialize named Go scalar results ([#152](https://github.com/grx-gql/grx/issues/152)) ([02688f8](https://github.com/grx-gql/grx/commit/02688f89582e52f497f6c98991f2b622fde735fa))
* **exec:** validate GraphQL Int literal bounds before execution ([#135](https://github.com/grx-gql/grx/issues/135)) ([a3159b7](https://github.com/grx-gql/grx/commit/a3159b72b81895bb0fc9a271ccb76df4896d4128))
* **schema:** emit GraphQL-compatible string escapes ([#143](https://github.com/grx-gql/grx/issues/143)) ([a5a7984](https://github.com/grx-gql/grx/commit/a5a79840919e70d80b7af7eed14a6f410c45732d))
* **schema:** preserve descriptions when printing SDL ([#144](https://github.com/grx-gql/grx/issues/144)) ([b3aba61](https://github.com/grx-gql/grx/commit/b3aba61d9f39f612f06715c51441a43ef6b8f7e6))
* **schema:** preserve typed input field defaults in SDL ([#142](https://github.com/grx-gql/grx/issues/142)) ([4ccbf46](https://github.com/grx-gql/grx/commit/4ccbf462f131442cc64cffdbc85e1f1a6584e1b0))
* **schema:** reject overflowing numeric tag defaults ([#134](https://github.com/grx-gql/grx/issues/134)) ([8ffd84b](https://github.com/grx-gql/grx/commit/8ffd84bd59d3fa822f69d52fd1fed2fb80f4241e))
* **schema:** serialize nullable enum results with typed lookups ([#149](https://github.com/grx-gql/grx/issues/149)) ([f61fe02](https://github.com/grx-gql/grx/commit/f61fe0231bf0f4aad8feb74f7f51164a2c41532f))


### ⚡ Performance

* **exec:** reuse validated scalar results without reboxing ([#150](https://github.com/grx-gql/grx/issues/150)) ([d48ae36](https://github.com/grx-gql/grx/commit/d48ae36bbf6c1c4b8aace791c19a8e3a4990ffef))
* **exec:** track source lines once while parsing queries ([#151](https://github.com/grx-gql/grx/issues/151)) ([2fce8a3](https://github.com/grx-gql/grx/commit/2fce8a3557079bea2aa682202690e06915f77c42))


### 🧹 Chores

* **deps-dev:** bump @tailwindcss/postcss from 4.3.4 to 4.3.5 in /docs ([#251](https://github.com/grx-gql/grx/issues/251)) ([b41163a](https://github.com/grx-gql/grx/commit/b41163a32e35413a2dc6aab0db963a1bafe924ae))
* **deps:** bump actions/upload-pages-artifact from 5.0.0 to 5.0.1 ([#249](https://github.com/grx-gql/grx/issues/249)) ([d38e67d](https://github.com/grx-gql/grx/commit/d38e67d6c69ad2d7bfc7367eaa6b3af0be5fae46))
* **deps:** bump fumadocs-mdx from 16.1.2 to 16.1.6 in /docs ([#254](https://github.com/grx-gql/grx/issues/254)) ([8a9cbc1](https://github.com/grx-gql/grx/commit/8a9cbc1ddf767de438e6fa82b3f1c0a3c20402e3))
* **deps:** bump github.com/graph-gophers/graphql-go from 1.11.1 to 1.11.2 in /benchmark ([#248](https://github.com/grx-gql/grx/issues/248)) ([74e623c](https://github.com/grx-gql/grx/commit/74e623c8145f64648536c8eb0455d4f356a50873))
* **deps:** bump github.com/redis/go-redis/v9 from 9.24.0 to 9.24.1 in /pubsub/redis ([#250](https://github.com/grx-gql/grx/issues/250)) ([63b6857](https://github.com/grx-gql/grx/commit/63b6857c09d5d583c9cdf79cfa210c82cc4ddf1c))
* **deps:** bump googleapis/release-please-action from 5.0.2 to 5.0.3 ([#252](https://github.com/grx-gql/grx/issues/252)) ([028b21a](https://github.com/grx-gql/grx/commit/028b21a55c1e4e587dfcb263fdba7e510eb8b21f))
* **deps:** bump next from 16.4.5 to 16.5.3 in /docs ([#253](https://github.com/grx-gql/grx/issues/253)) ([bfa7ce8](https://github.com/grx-gql/grx/commit/bfa7ce82443e5baae30c9a77a023e6e9f916a5f9))

## [0.9.2](https://github.com/grx-gql/grx/compare/v0.9.1...v0.9.2) (2026-12-16)


### 🐛 Fixed

* **exec:** reject typed nil subscription channels before streaming ([#176](https://github.com/grx-gql/grx/issues/176)) ([017467d](https://github.com/grx-gql/grx/commit/017467d0e8de33c9c3e70c6745c08dd5cb6c6381))
* **http:** stop dispatching canceled requests and batch operations ([#164](https://github.com/grx-gql/grx/issues/164)) ([67cc27e](https://github.com/grx-gql/grx/commit/67cc27ed974d250cff967c0528a0da636d9c30e5))
* **redis:** resolve the root module for external consumers ([#233](https://github.com/grx-gql/grx/issues/233)) ([407ef84](https://github.com/grx-gql/grx/commit/407ef84882024ffc3ea91e0720813f2506bc15ef))

## [0.9.1](https://github.com/grx-gql/grx/compare/v0.9.0...v0.9.1) (2026-12-16)


### 🐛 Fixed

* **ci:** select current Go patch releases for test jobs ([#137](https://github.com/grx-gql/grx/issues/137)) ([8b765a2](https://github.com/grx-gql/grx/commit/8b765a24c6eacd37437a4b33b7eee7c481068f48))
* **client:** skip encoding and dispatch for canceled requests ([#166](https://github.com/grx-gql/grx/issues/166)) ([f987108](https://github.com/grx-gql/grx/commit/f9871088389b1ab73ef968aabb6d9cc40d3c5a27))
* **docs:** align Fumadocs packages and load the MDX 16 table of contents ([#148](https://github.com/grx-gql/grx/issues/148)) ([a324df2](https://github.com/grx-gql/grx/commit/a324df2f51a18e4083f70db35b7a0c7c882ef8b0))
* **docs:** update the preview server to remove flagged dependencies ([#132](https://github.com/grx-gql/grx/issues/132)) ([d6855d7](https://github.com/grx-gql/grx/commit/d6855d7a1cee68fa054614277a8130e3fb2e68c7))
* **docs:** update transitive semver to 7.8.6 ([#157](https://github.com/grx-gql/grx/issues/157)) ([618a4a0](https://github.com/grx-gql/grx/commit/618a4a085329592b26342fa825fbb51bebfbcc6a))
* **pubsub:** skip in-memory subscriptions for canceled contexts ([#229](https://github.com/grx-gql/grx/issues/229)) ([f37285f](https://github.com/grx-gql/grx/commit/f37285f6bdf67ccbb5cac1d9957c42027a60aaa0))
* **schema:** bind list arguments to fixed-size Go arrays ([#146](https://github.com/grx-gql/grx/issues/146)) ([3f75e33](https://github.com/grx-gql/grx/commit/3f75e3352b115d577b17cfecc15f4fccec761d35))
* **schema:** return concrete resolver errors without a reflection panic ([#192](https://github.com/grx-gql/grx/issues/192)) ([914bac5](https://github.com/grx-gql/grx/commit/914bac58ef2e38446aaa50acde15c660265118cf))
* **sse:** avoid copying the active counter during request matching ([#227](https://github.com/grx-gql/grx/issues/227)) ([1b92351](https://github.com/grx-gql/grx/commit/1b92351daa207183e3ef6c9ca76b3b17d35de6ed))


### 🧹 Chores

* **deps:** bump actions/setup-go from 7.0.0 to 7.1.0 ([#119](https://github.com/grx-gql/grx/issues/119)) ([550f7e2](https://github.com/grx-gql/grx/commit/550f7e24dab35aed0149e383f83c3bdd0ff5a8f0))
* **deps:** bump actions/setup-node from 7.1.0 to 7.2.0 ([#123](https://github.com/grx-gql/grx/issues/123)) ([9210c01](https://github.com/grx-gql/grx/commit/9210c015cd999d5575f5910cea2bdb2277a025cc))
* **deps:** bump cn from 0.5.1 to 0.5.2 in /docs ([#114](https://github.com/grx-gql/grx/issues/114)) ([0c73f0d](https://github.com/grx-gql/grx/commit/0c73f0da6a391e7524a626e4155eac9804cfaad6))
* **deps:** bump github.com/alicebob/miniredis/v2 in /pubsub/redis ([#122](https://github.com/grx-gql/grx/issues/122)) ([e599653](https://github.com/grx-gql/grx/commit/e5996539fbf7bcbd90c57d795fe536788b145fd4))
* **deps:** bump github.com/gin-contrib/cors in /integration/cors ([#113](https://github.com/grx-gql/grx/issues/113)) ([f04ab48](https://github.com/grx-gql/grx/commit/f04ab48123dcd30b2b827656863cc1ce4e04bfbb))
* **deps:** bump github.com/graph-gophers/graphql-go in /benchmark ([#120](https://github.com/grx-gql/grx/issues/120)) ([6bb3724](https://github.com/grx-gql/grx/commit/6bb3724c3f91fb36e2b4010645ee897c6260baf2))
* **deps:** bump github.com/redis/go-redis/v9 in /pubsub/redis ([#121](https://github.com/grx-gql/grx/issues/121)) ([00fb67d](https://github.com/grx-gql/grx/commit/00fb67df4a558acca9c2fe4cf6e8445d28b39d28))
* **deps:** bump googleapis/release-please-action from 5.0.0 to 5.0.2 ([#124](https://github.com/grx-gql/grx/issues/124)) ([37cb83f](https://github.com/grx-gql/grx/commit/37cb83f6a0f08e6c87dd8524c85861d8067713ea))
* **deps:** bump lucide-react from 1.69.0 to 1.91.0 in /docs ([#116](https://github.com/grx-gql/grx/issues/116)) ([521d57b](https://github.com/grx-gql/grx/commit/521d57b48e8ab03b1f4a7624000b6e2c26d94d94))

## [0.9.0](https://github.com/grx-gql/grx/compare/v0.8.3...v0.9.0) (2026-11-10)


### ✨ Added

* **server:** run playground subscriptions over SSE on SSE-only servers ([#111](https://github.com/grx-gql/grx/issues/111)) ([dc14a0f](https://github.com/grx-gql/grx/commit/dc14a0fd0612388a726176dd7fc69eaeeb868a28))
* **server:** upgrade bundled playground to GraphiQL 6 ([#109](https://github.com/grx-gql/grx/issues/109)) ([c959df7](https://github.com/grx-gql/grx/commit/c959df707bdec9f4b575a9d1356c5c579f2f30bb))


### 🧹 Chores

* **deps:** bump github.com/andybalholm/brotli from 1.2.6 to 1.2.8 ([#101](https://github.com/grx-gql/grx/issues/101)) ([680bcec](https://github.com/grx-gql/grx/commit/680bcec7999c028aa6a90df949cf7b8f7bdb6552))

## [0.8.3](https://github.com/grx-gql/grx/compare/v0.8.2...v0.8.3) (2026-11-09)


### 📚 Documentation

* migrate documentation site from VitePress to Fumadocs ([#96](https://github.com/grx-gql/grx/issues/96)) ([0abfba2](https://github.com/grx-gql/grx/commit/0abfba2fde52925456c7c137c7677bc32cfe11b9))


### 🧹 Chores

* **deps-dev:** bump @tailwindcss/postcss from 4.3.3 to 4.3.4 in /docs ([#106](https://github.com/grx-gql/grx/issues/106)) ([0ef2486](https://github.com/grx-gql/grx/commit/0ef2486b68a263699c852366fe4c9f11ba28f05f))
* **deps:** bump fumadocs-core from 16.17.9 to 16.18.0 in /docs ([#105](https://github.com/grx-gql/grx/issues/105)) ([66c7574](https://github.com/grx-gql/grx/commit/66c757409dea856be328ac93aa94fa56df2cf7be))
* **deps:** bump fumadocs-mdx from 15.4.10 to 15.5.0 in /docs ([#108](https://github.com/grx-gql/grx/issues/108)) ([1101b64](https://github.com/grx-gql/grx/commit/1101b64dddc59b9e7d34c5dcaf2f9e72396d5e46))
* **deps:** bump github.com/gin-contrib/cors in /integration/cors ([#104](https://github.com/grx-gql/grx/issues/104)) ([8ce5589](https://github.com/grx-gql/grx/commit/8ce55892706c05c978dca011dbe8b72a32cf5968))
* **deps:** bump github.com/gofiber/fiber/v2 in /integration/cors ([#99](https://github.com/grx-gql/grx/issues/99)) ([d605339](https://github.com/grx-gql/grx/commit/d6053393f0cd5c43b4e82cf1d264fc1fe4ec8733))
* **deps:** bump github.com/graph-gophers/graphql-go in /benchmark ([#102](https://github.com/grx-gql/grx/issues/102)) ([4fe2abc](https://github.com/grx-gql/grx/commit/4fe2abc0f484fc0a358f5759f794ad9afc74882b))
* **deps:** bump lucide-react from 1.66.0 to 1.69.0 in /docs ([#103](https://github.com/grx-gql/grx/issues/103)) ([ba6bf1e](https://github.com/grx-gql/grx/commit/ba6bf1eb123fd7852a4db079f4eaa2a50948d4ae))
* **deps:** bump next from 16.4.2 to 16.4.3 in /docs ([#100](https://github.com/grx-gql/grx/issues/100)) ([e485254](https://github.com/grx-gql/grx/commit/e485254d3e4d706002694497f741a1349e5a75a9))
* **deps:** bump next from 16.4.3 to 16.4.5 in /docs ([#107](https://github.com/grx-gql/grx/issues/107)) ([dad0d21](https://github.com/grx-gql/grx/commit/dad0d21afdc7f0356f3197313464d39d6e3f266b))

## [0.8.2](https://github.com/grx-gql/grx/compare/v0.8.1...v0.8.2) (2026-10-30)


### 🐛 Fixed

* **exec:** detect operation kind for single named op without operationName ([#92](https://github.com/grx-gql/grx/issues/92)) ([418838f](https://github.com/grx-gql/grx/commit/418838fc67a3b45d58b1a6e8083597ade007d35a))
* **websocket:** propagate request context values to OnConnect ([#94](https://github.com/grx-gql/grx/issues/94)) ([69e94d6](https://github.com/grx-gql/grx/commit/69e94d6b3b755c57e7c906d76a7884e137903f84))


### ⚡ Performance

* reduce allocations on executor hot path and clean up dead code ([#93](https://github.com/grx-gql/grx/issues/93)) ([cb5e78c](https://github.com/grx-gql/grx/commit/cb5e78c81d7e21a5775cf15b1d5447d1087befff))

## [0.8.1](https://github.com/grx-gql/grx/compare/v0.8.0...v0.8.1) (2026-10-24)


### 🧹 Chores

* **deps-dev:** bump vue from 3.5.43 to 3.5.44 in /docs ([#89](https://github.com/grx-gql/grx/issues/89)) ([9b1eebd](https://github.com/grx-gql/grx/commit/9b1eebd8fd1f2034f55acf49579665dc4e5914af))
* **deps:** bump github.com/alicebob/miniredis/v2 in /pubsub/redis ([#88](https://github.com/grx-gql/grx/issues/88)) ([6c72739](https://github.com/grx-gql/grx/commit/6c727399f626e1ce72ef40133a1fac0589dec4d1))
* **deps:** bump github.com/go-chi/chi/v5 in /integration/cors ([#87](https://github.com/grx-gql/grx/issues/87)) ([8be9713](https://github.com/grx-gql/grx/commit/8be97138e70c0e6dde5702605b6e94fafb1b620e))

## [0.8.0](https://github.com/grx-gql/grx/compare/v0.7.1...v0.8.0) (2026-10-11)


### ✨ Added

* add request-scoped resolver batching ([#80](https://github.com/grx-gql/grx/issues/80)) ([550c3c9](https://github.com/grx-gql/grx/commit/550c3c94b0d245d04f25c71a5257dfa7e38a1750))


### 🐛 Fixed

* configure conventional commit version bumps ([#86](https://github.com/grx-gql/grx/issues/86)) ([4ad22aa](https://github.com/grx-gql/grx/commit/4ad22aa581c12f874516892dabd264601afad68f))


### 🧹 Chores

* **deps:** bump actions/setup-go from 6.5.0 to 7.0.0 ([#81](https://github.com/grx-gql/grx/issues/81)) ([b020eb2](https://github.com/grx-gql/grx/commit/b020eb2365c860d82631e3430164f4039254b058))
* **deps:** bump github.com/alicebob/miniredis/v2 in /pubsub/redis ([#84](https://github.com/grx-gql/grx/issues/84)) ([d5fea4e](https://github.com/grx-gql/grx/commit/d5fea4eab8501ff5c532d62fac967fce68b5b9e9))
* **deps:** bump github.com/go-chi/chi/v5 in /integration/cors ([#82](https://github.com/grx-gql/grx/issues/82)) ([986e536](https://github.com/grx-gql/grx/commit/986e536bf981a7480da99a1fef25d9385181ca0a))
* **deps:** bump github.com/redis/go-redis/v9 from 9.7.0 to 9.23.0 in /pubsub/redis ([#83](https://github.com/grx-gql/grx/issues/83)) ([1e686d4](https://github.com/grx-gql/grx/commit/1e686d4b7d310fdd8dbd9e114b1dd4c8ca7b12da))

## [0.7.1](https://github.com/grx-gql/grx/compare/v0.7.0...v0.7.1) (2026-10-11)


### 🐛 Fixed

* integrate verified roadmap audit fixes ([#73](https://github.com/grx-gql/grx/issues/73)) ([be03903](https://github.com/grx-gql/grx/commit/be0390371812339c8423aad23baeceb059c45275))


### 🧹 Chores

* add dependabot configuration ([#51](https://github.com/grx-gql/grx/issues/51)) ([9157528](https://github.com/grx-gql/grx/commit/9157528fe5e58bfcf10bb658b8d798c384d79133))
* **deps-dev:** bump vue from 3.5.34 to 3.5.43 in /docs ([#61](https://github.com/grx-gql/grx/issues/61)) ([ec8d4a7](https://github.com/grx-gql/grx/commit/ec8d4a7d0f2e5bc4ec7455e8e1418cbee0521126))
* **deps:** bump actions/checkout from 6.1.0 to 7.0.1 ([#60](https://github.com/grx-gql/grx/issues/60)) ([2a2d241](https://github.com/grx-gql/grx/commit/2a2d24155e8152ad5f601b8b002bc5468a098220))
* **deps:** bump actions/deploy-pages from 4.0.5 to 5.0.1 ([#55](https://github.com/grx-gql/grx/issues/55)) ([60dd063](https://github.com/grx-gql/grx/commit/60dd063f55e756aa47f6d8a2020d7d48a5b0953d))
* **deps:** bump actions/setup-go from 6.5.0 to 7.0.0 ([#56](https://github.com/grx-gql/grx/issues/56)) ([ce2fd78](https://github.com/grx-gql/grx/commit/ce2fd787a540e5261cd9877a27de30cefe2dbee2))
* **deps:** bump actions/setup-node from 6.5.0 to 7.1.0 ([#63](https://github.com/grx-gql/grx/issues/63)) ([ead9397](https://github.com/grx-gql/grx/commit/ead9397445c16807afbd263a26670649fe7c1458))
* **deps:** bump actions/upload-pages-artifact from 3.0.1 to 5.0.0 ([#58](https://github.com/grx-gql/grx/issues/58)) ([1d2b73c](https://github.com/grx-gql/grx/commit/1d2b73cdbe1f2c6f8d46738775aa8613df8dd29c))
* **deps:** bump github.com/andybalholm/brotli from 1.2.0 to 1.2.6 ([#57](https://github.com/grx-gql/grx/issues/57)) ([45323a3](https://github.com/grx-gql/grx/commit/45323a3f27c5934934e2cc4c43fac0bba31789a3))
* **deps:** bump github.com/gin-contrib/cors from 1.7.6 to 1.7.9 in /integration/cors ([#62](https://github.com/grx-gql/grx/issues/62)) ([ba89956](https://github.com/grx-gql/grx/commit/ba89956649c061db370a0e4aadc5b458878084dc))
* **deps:** bump github.com/gin-gonic/gin in /integration/cors ([#65](https://github.com/grx-gql/grx/issues/65)) ([91e6bc2](https://github.com/grx-gql/grx/commit/91e6bc2fe557f56fe3c72dd5e705339a180d5e8d))
* **deps:** bump github.com/gofiber/fiber/v2 in /integration/cors ([#64](https://github.com/grx-gql/grx/issues/64)) ([ea4f0e5](https://github.com/grx-gql/grx/commit/ea4f0e5eedf470a92114110687007c8010563f08))
* **deps:** bump github.com/graph-gophers/graphql-go in /benchmark ([#59](https://github.com/grx-gql/grx/issues/59)) ([d468a69](https://github.com/grx-gql/grx/commit/d468a69a91886c2df3c4fbafe4643e3d84531df1))

## [0.7.0](https://github.com/grx-gql/grx/compare/v0.6.0...v0.7.0) (2026-10-11)


### ⚠ BREAKING CHANGES

* rename graph.NewSchema and graph.New constructors to graph.Schema and require an explicit pubsub bus for the subscription schema.
* rename graph.NewSchema and graph.New constructors to graph.Schema and require an explicit pubsub bus for the subscription schema.
* rename graph.NewSchema and graph.New constructors to graph.Schema and require an explicit pubsub bus for the subscription schema.

### refactor

* standardize graph schema constructors ([#6](https://github.com/grx-gql/grx/issues/6)) ([96b57ca](https://github.com/grx-gql/grx/commit/96b57ca5d78b24a37bf49cc5f9392fc1955d58f6))


### 🐛 Fixed

* **exec:** treat typed nil pointers as null in completeValue ([#2](https://github.com/grx-gql/grx/issues/2)) ([d538835](https://github.com/grx-gql/grx/commit/d538835e98bddce72928a5646d08c0839a25e8cc))


### 📚 Documentation

* add contributing guide and MIT license, drop AI assistant files ([#3](https://github.com/grx-gql/grx/issues/3)) ([c5410bf](https://github.com/grx-gql/grx/commit/c5410bfa0613b08ef561ed73bf6a165223a1f3a6))
* rewrite documentation structure and guides ([#7](https://github.com/grx-gql/grx/issues/7)) ([3860e62](https://github.com/grx-gql/grx/commit/3860e62e0f7102ee5d87061e32ce4418f7818128))


### 🧹 Chores

* pin GitHub Actions to commit hashes ([#8](https://github.com/grx-gql/grx/issues/8)) ([b3f71ed](https://github.com/grx-gql/grx/commit/b3f71ed516ba69e09d306964ab1323a49690a2aa))

## [0.6.0](https://github.com/grx-gql/grx/compare/v0.5.0...v0.6.0) (2026-05-24)


### ⚠ BREAKING CHANGES

* flatten module layout and migrate import paths under grx-gql/grx

### ✨ Added

* add configurable server HTTP options ([43c9335](https://github.com/grx-gql/grx/commit/43c9335df11625ba7372876243aae8d63e84a21f))
* add enum scalar interface union and default value support ([9c75e51](https://github.com/grx-gql/grx/commit/9c75e516246a4f9eda692eac8b12492756ec7906))
* add GraphQL fragments directives and SDL export ([26a5440](https://github.com/grx-gql/grx/commit/26a5440e2ecf75ebead896d31e7b62396ab2308e))
* add GraphQL HTTP client ([a6c22ac](https://github.com/grx-gql/grx/commit/a6c22ac82701c0b31cda60475573b1237ae884a0))
* add GraphQL HTTP client ([b227c4c](https://github.com/grx-gql/grx/commit/b227c4c4bcd0f8ce5d66b6f1413ea4d439a3a431))
* add GraphQL response locations extensions and ordered output ([6bfe5cd](https://github.com/grx-gql/grx/commit/6bfe5cdac57b5257aa25afb76394599b414d20eb))
* add GraphQL response locations extensions and ordered output ([9d3d6e9](https://github.com/grx-gql/grx/commit/9d3d6e9b51d11fbaf21d8371fc95d322c7bb74c4))
* add runtime observability options ([96f8ddb](https://github.com/grx-gql/grx/commit/96f8ddb65844abc750c634a823e334ceccace264))
* add schema coordinate resolution ([a63f909](https://github.com/grx-gql/grx/commit/a63f909f59ff712fbb1d710d5806deca75535e4a))
* clean up and more features implemented ([b7ba361](https://github.com/grx-gql/grx/commit/b7ba3615071665ae0ff5a679e3d496091fb4b7ce))
* complete GraphQL execution and introspection parity ([fd851bd](https://github.com/grx-gql/grx/commit/fd851bdd94ddde59577882d5f9a713e39d0d4e37)), closes [#8](https://github.com/grx-gql/grx/issues/8) [#9](https://github.com/grx-gql/grx/issues/9)
* complete GraphQL response format parity and sync roadmap ([6737b59](https://github.com/grx-gql/grx/commit/6737b599bfcae9ddb553a4c44fd3712d45bdd520)), closes [#11](https://github.com/grx-gql/grx/issues/11)
* complete GraphQL response format parity and sync roadmap ([558a887](https://github.com/grx-gql/grx/commit/558a8870cfc4f7d8cce6cc8f2f12ebb18747d0d7)), closes [#11](https://github.com/grx-gql/grx/issues/11)
* expand websocket transport controls ([5271f5a](https://github.com/grx-gql/grx/commit/5271f5a600ce6e949c3286b7c10c32d4eeb25d03))
* GraphQL execution and introspection parity ([2036cd0](https://github.com/grx-gql/grx/commit/2036cd0eee68e9bc6f3f9114bb11db5fec8179d8))
* GraphQL validation and response format parity ([aef5bd2](https://github.com/grx-gql/grx/commit/aef5bd2add8ffd1aa3dd482e1883fcf045d98747))
* implement GraphQL security controls ([e9d0f88](https://github.com/grx-gql/grx/commit/e9d0f883811df80d372fc6e9972e8bf911a2ee58))
* implement GraphQL security controls ([b9cd277](https://github.com/grx-gql/grx/commit/b9cd27749a9febf7ff9d884e16827a91503ac42f))
* implement SDL parser, type system metadata, and built-in directive parity ([7016c5a](https://github.com/grx-gql/grx/commit/7016c5a417c9222d28e9494891363167d3bd7157))
* split subscription example from basic server ([1c68e11](https://github.com/grx-gql/grx/commit/1c68e11c70cdaa4d65cf48b4d0fc42c3db047cc2))


### 🐛 Fixed

* align graphql execution with spec and preserve hot paths ([68e0e0d](https://github.com/grx-gql/grx/commit/68e0e0d1bb017a520d987ac9fe322de6455b899b))
* align graphql execution with spec and preserve hot paths ([a0f0385](https://github.com/grx-gql/grx/commit/a0f0385df31c950af8a6eec30b9a116e15d9515d))
* **ci:** gh workflows ([2d02fce](https://github.com/grx-gql/grx/commit/2d02fce887fff9fed7115217dd72cdd8b32644b2))
* **ci:** gh workflows ([5a5e2f1](https://github.com/grx-gql/grx/commit/5a5e2f1dc8b6be4a50d56d6c9bf8bfdcbd33e1c1))
* complete graphql validation parity ([d049abe](https://github.com/grx-gql/grx/commit/d049abe1dcdc1991f481ff7e370f055c00a149c1))
* create release tag during manual workflow dispatch ([3aefe6d](https://github.com/grx-gql/grx/commit/3aefe6dbb897bd00f9972bca46db5f858ca8c2bb))
* **docs:** drop dead docs/changelog link from changelog pages ([f4ab88a](https://github.com/grx-gql/grx/commit/f4ab88aa0f9277c306a5ca43ae823dc97d68f96e))
* format introspection defaultValue as SDL literal string ([205714e](https://github.com/grx-gql/grx/commit/205714e20ca8c7daf3cf506d3734eae06ec6bcee))
* format introspection defaultValue as SDL literal string ([7de42ba](https://github.com/grx-gql/grx/commit/7de42ba809a8cd4215a183f6f5ebd944231043d6))
* harden graphql validation and execution limit ([ccb4ff9](https://github.com/grx-gql/grx/commit/ccb4ff92ed9b8fe4a3bff339a6f2d7ba292b5bc8))
* prevent double-close race in Memory pubsub unsubscribe ([b1c48b0](https://github.com/grx-gql/grx/commit/b1c48b07d5513b921988197668b7545a75167d4e))
* release workflow ([324a339](https://github.com/grx-gql/grx/commit/324a339ca22bd06cedcb421b0ba2afcd3a7b4560))
* release workflow ([e21a354](https://github.com/grx-gql/grx/commit/e21a354b443effb287c5b92582644938bf9c865c))
* resolve env context unavailable in job-level if condition ([d53ee61](https://github.com/grx-gql/grx/commit/d53ee610e9a660179d7c80131e1ee662ece73393))
* test coverage ([4d47081](https://github.com/grx-gql/grx/commit/4d47081821e7bdb97508940b0873162fb6e66626))
* test coverage ([d86ebbe](https://github.com/grx-gql/grx/commit/d86ebbeacc44e5be1726c9dfa8305d5165616bf8))


### 📚 Documentation

* clean up ([6f81ace](https://github.com/grx-gql/grx/commit/6f81acea0d09050978ee45ab2339fa8acad7d232))
* clean up ([c2ba814](https://github.com/grx-gql/grx/commit/c2ba8144a5c80871581de92ba791ccfa1fe37635))
* collapse sidebar groups by default ([161e62c](https://github.com/grx-gql/grx/commit/161e62cd93f3703db4e3503ebefa846a828fe81b))
* collapse sidebar groups by default ([801da50](https://github.com/grx-gql/grx/commit/801da5047abdc8c9941d9c56a9ee39ef7b46a9f1))
* link changelog from GitHub, remove mirrored page ([233f28f](https://github.com/grx-gql/grx/commit/233f28fd7a05fbf00979f6ba953a12a3fccfd2c2))
* link changelog from GitHub, remove mirrored page ([7a01f2f](https://github.com/grx-gql/grx/commit/7a01f2f472181fb038376e0706a34d47a760c3af))
* migrate documentation site to VitePress ([8f5ec81](https://github.com/grx-gql/grx/commit/8f5ec81555da34fb16a977a7aebde43d3d3e3cd4))
* remove RELEASING.md ([af4bad1](https://github.com/grx-gql/grx/commit/af4bad10f3be4dc57b7e7fc24f4495d8a2f80eb8))
* remove RELEASING.md ([0a1d03f](https://github.com/grx-gql/grx/commit/0a1d03f95040f445b18103ddc8df870385b065ff))
* sync roadmap parity status ([b35d643](https://github.com/grx-gql/grx/commit/b35d643aa15242911c49f2f3e0db2e165353ca88))
* update roadmap ([890881e](https://github.com/grx-gql/grx/commit/890881e03a6cb93534c9f3534b4c6dd12e95ccab))


### 🧹 Chores

* add library coverage target ([4d73f36](https://github.com/grx-gql/grx/commit/4d73f36a852fa851b0e406db19e431fed7a62424))
* **changelog:** resync docs/changelog.md via sync-changelog script ([795c08a](https://github.com/grx-gql/grx/commit/795c08a08095345dc48d6f0438fc791c264e75c2))
* **ci:** clean up workflow ([895d7f5](https://github.com/grx-gql/grx/commit/895d7f5be22108c7c8d49d3f4bf0de6ccb09a309))
* **ci:** clean up workflow ([ac6bcac](https://github.com/grx-gql/grx/commit/ac6bcac630dedc4137b16f3df1d4733946796aca))
* **ci:** drop tag-verify job from Release workflow ([4762e51](https://github.com/grx-gql/grx/commit/4762e51d79765ececcdda511aed4ca30f2237e18))
* **ci:** drop tag-verify job from Release workflow ([bf64b11](https://github.com/grx-gql/grx/commit/bf64b110bdd684b3d870511b3ddcc955f6c21d68))
* **ci:** simplify release workflow ([1cdd693](https://github.com/grx-gql/grx/commit/1cdd69303503618480c5dced2da2566e41a7c16c))
* flatten module layout and migrate import paths under grx-gql/grx ([1726fe5](https://github.com/grx-gql/grx/commit/1726fe5ab51a1ae96ceb2d4ce5791b98e1ce9289))
* ignore basic example build output ([d30fa83](https://github.com/grx-gql/grx/commit/d30fa8335845cdd97b21a789800e55023a2f45f6))
* init project ([06567cd](https://github.com/grx-gql/grx/commit/06567cdef682f20934e1d8527e1a6f84de84ab45))
* **main:** release 0.4.0 ([8fba753](https://github.com/grx-gql/grx/commit/8fba753ecef0d892b826e917ee53720521b1bd90))
* **main:** release 0.4.0 ([946ef36](https://github.com/grx-gql/grx/commit/946ef3695e80e770436222890402802677b9c3b6))
* **main:** release 0.4.1 ([4682959](https://github.com/grx-gql/grx/commit/468295923babf2d2c071f174febe162668b727d5))
* **main:** release 0.4.1 ([db92248](https://github.com/grx-gql/grx/commit/db922487ce1f566f3019a24b92e2e792a122a28f))
* **main:** release 0.4.2 ([e626988](https://github.com/grx-gql/grx/commit/e62698835abab714023549fe2791d1608d76d97d))
* **main:** release 0.4.2 ([310ad92](https://github.com/grx-gql/grx/commit/310ad921cc9e82342464c46a3b532980293a9356))
* **main:** release 0.5.0 ([aeb54d2](https://github.com/grx-gql/grx/commit/aeb54d2aa165c88cd2d598e8e071e091f45500c6))
* **main:** release 0.5.0 ([943bb0c](https://github.com/grx-gql/grx/commit/943bb0c473b8a35a45402bfe1aa3e4d2df6c5579))

## [0.5.0](https://github.com/grx-gql/grx/compare/v0.4.2...v0.5.0) (2026-05-24)


### ⚠ BREAKING CHANGES

* flatten module layout and migrate import paths under grx-gql/grx

### ✨ Added

* add configurable server HTTP options ([43c9335](https://github.com/grx-gql/grx/commit/43c9335df11625ba7372876243aae8d63e84a21f))
* add enum scalar interface union and default value support ([9c75e51](https://github.com/grx-gql/grx/commit/9c75e516246a4f9eda692eac8b12492756ec7906))
* add GraphQL fragments directives and SDL export ([26a5440](https://github.com/grx-gql/grx/commit/26a5440e2ecf75ebead896d31e7b62396ab2308e))
* add GraphQL HTTP client ([a6c22ac](https://github.com/grx-gql/grx/commit/a6c22ac82701c0b31cda60475573b1237ae884a0))
* add GraphQL HTTP client ([b227c4c](https://github.com/grx-gql/grx/commit/b227c4c4bcd0f8ce5d66b6f1413ea4d439a3a431))
* add GraphQL response locations extensions and ordered output ([6bfe5cd](https://github.com/grx-gql/grx/commit/6bfe5cdac57b5257aa25afb76394599b414d20eb))
* add GraphQL response locations extensions and ordered output ([9d3d6e9](https://github.com/grx-gql/grx/commit/9d3d6e9b51d11fbaf21d8371fc95d322c7bb74c4))
* add runtime observability options ([96f8ddb](https://github.com/grx-gql/grx/commit/96f8ddb65844abc750c634a823e334ceccace264))
* add schema coordinate resolution ([a63f909](https://github.com/grx-gql/grx/commit/a63f909f59ff712fbb1d710d5806deca75535e4a))
* clean up and more features implemented ([b7ba361](https://github.com/grx-gql/grx/commit/b7ba3615071665ae0ff5a679e3d496091fb4b7ce))
* complete GraphQL execution and introspection parity ([fd851bd](https://github.com/grx-gql/grx/commit/fd851bdd94ddde59577882d5f9a713e39d0d4e37)), closes [#8](https://github.com/grx-gql/grx/issues/8) [#9](https://github.com/grx-gql/grx/issues/9)
* complete GraphQL response format parity and sync roadmap ([6737b59](https://github.com/grx-gql/grx/commit/6737b599bfcae9ddb553a4c44fd3712d45bdd520)), closes [#11](https://github.com/grx-gql/grx/issues/11)
* complete GraphQL response format parity and sync roadmap ([558a887](https://github.com/grx-gql/grx/commit/558a8870cfc4f7d8cce6cc8f2f12ebb18747d0d7)), closes [#11](https://github.com/grx-gql/grx/issues/11)
* expand websocket transport controls ([5271f5a](https://github.com/grx-gql/grx/commit/5271f5a600ce6e949c3286b7c10c32d4eeb25d03))
* GraphQL execution and introspection parity ([2036cd0](https://github.com/grx-gql/grx/commit/2036cd0eee68e9bc6f3f9114bb11db5fec8179d8))
* GraphQL validation and response format parity ([aef5bd2](https://github.com/grx-gql/grx/commit/aef5bd2add8ffd1aa3dd482e1883fcf045d98747))
* implement GraphQL security controls ([e9d0f88](https://github.com/grx-gql/grx/commit/e9d0f883811df80d372fc6e9972e8bf911a2ee58))
* implement GraphQL security controls ([b9cd277](https://github.com/grx-gql/grx/commit/b9cd27749a9febf7ff9d884e16827a91503ac42f))
* implement SDL parser, type system metadata, and built-in directive parity ([7016c5a](https://github.com/grx-gql/grx/commit/7016c5a417c9222d28e9494891363167d3bd7157))
* split subscription example from basic server ([1c68e11](https://github.com/grx-gql/grx/commit/1c68e11c70cdaa4d65cf48b4d0fc42c3db047cc2))


### 🐛 Fixed

* align graphql execution with spec and preserve hot paths ([68e0e0d](https://github.com/grx-gql/grx/commit/68e0e0d1bb017a520d987ac9fe322de6455b899b))
* align graphql execution with spec and preserve hot paths ([a0f0385](https://github.com/grx-gql/grx/commit/a0f0385df31c950af8a6eec30b9a116e15d9515d))
* **ci:** gh workflows ([2d02fce](https://github.com/grx-gql/grx/commit/2d02fce887fff9fed7115217dd72cdd8b32644b2))
* **ci:** gh workflows ([5a5e2f1](https://github.com/grx-gql/grx/commit/5a5e2f1dc8b6be4a50d56d6c9bf8bfdcbd33e1c1))
* complete graphql validation parity ([d049abe](https://github.com/grx-gql/grx/commit/d049abe1dcdc1991f481ff7e370f055c00a149c1))
* create release tag during manual workflow dispatch ([3aefe6d](https://github.com/grx-gql/grx/commit/3aefe6dbb897bd00f9972bca46db5f858ca8c2bb))
* **docs:** drop dead docs/changelog link from changelog pages ([f4ab88a](https://github.com/grx-gql/grx/commit/f4ab88aa0f9277c306a5ca43ae823dc97d68f96e))
* format introspection defaultValue as SDL literal string ([205714e](https://github.com/grx-gql/grx/commit/205714e20ca8c7daf3cf506d3734eae06ec6bcee))
* format introspection defaultValue as SDL literal string ([7de42ba](https://github.com/grx-gql/grx/commit/7de42ba809a8cd4215a183f6f5ebd944231043d6))
* harden graphql validation and execution limit ([ccb4ff9](https://github.com/grx-gql/grx/commit/ccb4ff92ed9b8fe4a3bff339a6f2d7ba292b5bc8))
* prevent double-close race in Memory pubsub unsubscribe ([b1c48b0](https://github.com/grx-gql/grx/commit/b1c48b07d5513b921988197668b7545a75167d4e))
* release workflow ([324a339](https://github.com/grx-gql/grx/commit/324a339ca22bd06cedcb421b0ba2afcd3a7b4560))
* release workflow ([e21a354](https://github.com/grx-gql/grx/commit/e21a354b443effb287c5b92582644938bf9c865c))
* resolve env context unavailable in job-level if condition ([d53ee61](https://github.com/grx-gql/grx/commit/d53ee610e9a660179d7c80131e1ee662ece73393))
* test coverage ([4d47081](https://github.com/grx-gql/grx/commit/4d47081821e7bdb97508940b0873162fb6e66626))
* test coverage ([d86ebbe](https://github.com/grx-gql/grx/commit/d86ebbeacc44e5be1726c9dfa8305d5165616bf8))


### 📚 Documentation

* clean up ([6f81ace](https://github.com/grx-gql/grx/commit/6f81acea0d09050978ee45ab2339fa8acad7d232))
* clean up ([c2ba814](https://github.com/grx-gql/grx/commit/c2ba8144a5c80871581de92ba791ccfa1fe37635))
* collapse sidebar groups by default ([161e62c](https://github.com/grx-gql/grx/commit/161e62cd93f3703db4e3503ebefa846a828fe81b))
* collapse sidebar groups by default ([801da50](https://github.com/grx-gql/grx/commit/801da5047abdc8c9941d9c56a9ee39ef7b46a9f1))
* link changelog from GitHub, remove mirrored page ([233f28f](https://github.com/grx-gql/grx/commit/233f28fd7a05fbf00979f6ba953a12a3fccfd2c2))
* link changelog from GitHub, remove mirrored page ([7a01f2f](https://github.com/grx-gql/grx/commit/7a01f2f472181fb038376e0706a34d47a760c3af))
* migrate documentation site to VitePress ([8f5ec81](https://github.com/grx-gql/grx/commit/8f5ec81555da34fb16a977a7aebde43d3d3e3cd4))
* remove RELEASING.md ([af4bad1](https://github.com/grx-gql/grx/commit/af4bad10f3be4dc57b7e7fc24f4495d8a2f80eb8))
* remove RELEASING.md ([0a1d03f](https://github.com/grx-gql/grx/commit/0a1d03f95040f445b18103ddc8df870385b065ff))
* sync roadmap parity status ([b35d643](https://github.com/grx-gql/grx/commit/b35d643aa15242911c49f2f3e0db2e165353ca88))
* update roadmap ([890881e](https://github.com/grx-gql/grx/commit/890881e03a6cb93534c9f3534b4c6dd12e95ccab))


### 🧹 Chores

* add library coverage target ([4d73f36](https://github.com/grx-gql/grx/commit/4d73f36a852fa851b0e406db19e431fed7a62424))
* **changelog:** resync docs/changelog.md via sync-changelog script ([795c08a](https://github.com/grx-gql/grx/commit/795c08a08095345dc48d6f0438fc791c264e75c2))
* **ci:** clean up workflow ([895d7f5](https://github.com/grx-gql/grx/commit/895d7f5be22108c7c8d49d3f4bf0de6ccb09a309))
* **ci:** clean up workflow ([ac6bcac](https://github.com/grx-gql/grx/commit/ac6bcac630dedc4137b16f3df1d4733946796aca))
* **ci:** drop tag-verify job from Release workflow ([4762e51](https://github.com/grx-gql/grx/commit/4762e51d79765ececcdda511aed4ca30f2237e18))
* **ci:** drop tag-verify job from Release workflow ([bf64b11](https://github.com/grx-gql/grx/commit/bf64b110bdd684b3d870511b3ddcc955f6c21d68))
* **ci:** simplify release workflow ([1cdd693](https://github.com/grx-gql/grx/commit/1cdd69303503618480c5dced2da2566e41a7c16c))
* flatten module layout and migrate import paths under grx-gql/grx ([1726fe5](https://github.com/grx-gql/grx/commit/1726fe5ab51a1ae96ceb2d4ce5791b98e1ce9289))
* ignore basic example build output ([d30fa83](https://github.com/grx-gql/grx/commit/d30fa8335845cdd97b21a789800e55023a2f45f6))
* init project ([06567cd](https://github.com/grx-gql/grx/commit/06567cdef682f20934e1d8527e1a6f84de84ab45))
* **main:** release 0.4.0 ([8fba753](https://github.com/grx-gql/grx/commit/8fba753ecef0d892b826e917ee53720521b1bd90))
* **main:** release 0.4.0 ([946ef36](https://github.com/grx-gql/grx/commit/946ef3695e80e770436222890402802677b9c3b6))
* **main:** release 0.4.1 ([4682959](https://github.com/grx-gql/grx/commit/468295923babf2d2c071f174febe162668b727d5))
* **main:** release 0.4.1 ([db92248](https://github.com/grx-gql/grx/commit/db922487ce1f566f3019a24b92e2e792a122a28f))
* **main:** release 0.4.2 ([e626988](https://github.com/grx-gql/grx/commit/e62698835abab714023549fe2791d1608d76d97d))
* **main:** release 0.4.2 ([310ad92](https://github.com/grx-gql/grx/commit/310ad921cc9e82342464c46a3b532980293a9356))

## [0.4.2](https://github.com/grx-gql/grx/compare/v0.4.1...v0.4.2) (2026-05-24)


### 📚 Documentation

* collapse sidebar groups by default ([263b5b3](https://github.com/grx-gql/grx/commit/263b5b3b515030eaabc6e537322127ede2d56471))
* collapse sidebar groups by default ([812cea4](https://github.com/grx-gql/grx/commit/812cea447cc4b8cd7c53f51e6b17b9bcd60f6c14))
* remove RELEASING.md ([ceaaaec](https://github.com/grx-gql/grx/commit/ceaaaec34b0d172d4044ef77ef9b709f2211dd56))
* remove RELEASING.md ([dddf912](https://github.com/grx-gql/grx/commit/dddf912bc91ab106b03f08ee04333b61a7a3c7ac))

## [0.4.1](https://github.com/grx-gql/grx/compare/v0.4.0...v0.4.1) (2026-05-24)


### 🧹 Chores

* **ci:** drop tag-verify job from Release workflow ([c379db7](https://github.com/grx-gql/grx/commit/c379db78fdb111370d1d7890c6a5d12b97897420))
* **ci:** drop tag-verify job from Release workflow ([e733c7f](https://github.com/grx-gql/grx/commit/e733c7f62806b92447e239bbad075f032eecf857))

## [0.4.0](https://github.com/grx-gql/grx/compare/v0.3.0...v0.4.0) (2026-05-24)

### ⚠ BREAKING CHANGES

- flatten module layout and migrate import paths under grx-gql/grx

### ✨ Added

- add runtime observability options ([21729c3](https://github.com/grx-gql/grx/commit/21729c35221d37f19a54361c304bcb74def95a67))
- add schema coordinate resolution ([89c6f4c](https://github.com/grx-gql/grx/commit/89c6f4ced16f5a0bdeae4089b30cb5770aee0149))
- expand websocket transport controls ([9b19a21](https://github.com/grx-gql/grx/commit/9b19a21237d765ccd17cdfbc4a1962d2d2f5709a))

### 🐛 Fixed

- **ci:** gh workflows ([a87aa63](https://github.com/grx-gql/grx/commit/a87aa63b409662947e9014270a61829a7d7a9dfa))
- **ci:** gh workflows ([73b5701](https://github.com/grx-gql/grx/commit/73b5701be234fecdc9bfc6077682bb9cfe9ee6ed))
- complete graphql validation parity ([61cbcf2](https://github.com/grx-gql/grx/commit/61cbcf28e6e7befb50c000cb5734529afed6ae4a))
- **docs:** drop dead docs/changelog link from changelog pages ([08944bd](https://github.com/grx-gql/grx/commit/08944bd47a173d69ae9d0a7edafd8ba862f4fa20))
- release workflow ([b8745c7](https://github.com/grx-gql/grx/commit/b8745c7787e9898ee6c91eef510bff59323fb2a2))
- release workflow ([78818bb](https://github.com/grx-gql/grx/commit/78818bb7c8ad8b77e57560b75436fc848d804c1e))
- test coverage ([7c590d8](https://github.com/grx-gql/grx/commit/7c590d890e5229e0bc93df5fed46a8fedb9a8343))
- test coverage ([7e6fea1](https://github.com/grx-gql/grx/commit/7e6fea1f087e753b9ff1a62bce740e52af6798ae))

### 📚 Documentation

- link changelog from GitHub, remove mirrored page ([2641eeb](https://github.com/grx-gql/grx/commit/2641eeb17491efb7c877f3929bb6497d8c249cc1))
- link changelog from GitHub, remove mirrored page ([d89e1da](https://github.com/grx-gql/grx/commit/d89e1da8a4d290dcd4bd79d3ccc4ad2fd979be37))
- sync roadmap parity status ([aef2a37](https://github.com/grx-gql/grx/commit/aef2a37e0c3d822ee5f5913f53415a33e13652f9))

### 🧹 Chores

- add library coverage target ([fbbe1d8](https://github.com/grx-gql/grx/commit/fbbe1d8598817121dd8e93fd4b17d886a76615b4))
- **changelog:** resync docs/changelog.md via sync-changelog script ([ff53f58](https://github.com/grx-gql/grx/commit/ff53f581a1e2b932b31308b7a26f726e5608e93e))
- **ci:** clean up workflow ([b344f0c](https://github.com/grx-gql/grx/commit/b344f0c9d1ac04a509a057cbb9fbff21ea63bdb2))
- **ci:** clean up workflow ([37a2aed](https://github.com/grx-gql/grx/commit/37a2aedd8355da3f166c1bd6f747cb7a31f3cc21))
- **ci:** simplify release workflow ([56d479b](https://github.com/grx-gql/grx/commit/56d479bd79a443a820329001ecd3a6cd501f5b01))
- flatten module layout and migrate import paths under grx-gql/grx ([c1233c1](https://github.com/grx-gql/grx/commit/c1233c1357d39519a43ef2054027dce6d1cb8b17))
