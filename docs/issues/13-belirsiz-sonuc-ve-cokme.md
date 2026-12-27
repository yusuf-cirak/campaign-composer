# 13: Belirsiz sonuç, çökme ve kapanma

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §2 (Düzgün kapanma), §6 (Belirsiz sonuç, İptal ve bitiş); D15, D19, D22, D41, D55

## Ne yapılacak

Provider yanıt vermezse veya worker gönderirken ölürse sistem mesajın akıbetini öğrenir. Kimse kaybolmaz; provider sorgusu çalışırken kimse iki mesaj almaz.

## Önce bitmesi gerekenler

- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)

## Dikkat

- Worker testte gerçekten öldürülür; düzgün kapanma ayrıca denenir.

## Kabul kriterleri

- [x] Worker şu anların her birinde öldürülür: seçimden sonra, `sending` yazıldıktan sonra, provider kabul ettikten sonra, sonuç yazılırken. Hepsinde kampanya tamamlanır ve herkes tam bir mesaj alır
  - `TestCrash_KilledSenderLosesNobody`
- [x] Provider yanıt verip Postgres yazması engellenmişken worker öldürülünce kabul Valkey'deki kayıttan yazılır, provider'a sorulmaz
  - `TestCrash_KilledSenderLosesNobody` (`while saving`)
- [x] Aynı durumda kayıt da yoksa provider'a sorulur; kaydın yokluğu tekrar gönderim başlatmaz
  - `TestCrash_KilledSenderLosesNobody` (`while saving without a receipt`)
- [x] Valkey kapalı veya yavaşken gönderim hızı düşmez ve herkes tam bir mesaj alır
  - `TestValkey_SendingDoesNotNeedIt`
- [x] Önceki denemenin kabul kaydı yeni deneme için kullanılmaz
  - `TestCrash_ReceiptOfAnOlderAttemptIsNoProof`
- [x] Yeniden başlayan iş `provider_sent` ve kesinleşmiş kişiler için provider'a hiç istek atmaz
  - `TestCrash_RestartedRunLeavesFinishedPeopleAlone`
- [x] Çökmeden sonra kanal en geç 2 dakikada gönderime devam eder; bu test gerçek ayarlarla `make test-e2e` içinde koşar
  - `make test-e2e`: `TestCrash_ChannelsGoOnWithinTwoMinutes`. İki worker öldürüldükten 81 saniye sonra iki kanal da sürdü (2026-12-27)
- [x] Provider kabul edip yanıt vermezse `batch_id` sorgusuyla `provider_sent` olur ve ikinci mesaj gitmez
  - `TestUnclear_AcceptedWithoutAnAnswerIsFound`
- [x] İki sorguda da bulunmayan mesaj en fazla 2 kez yeniden gönderilir ve olası çift gönderim metrikte sayılır
  - `TestUnclear_LostMessageGoesOutTwiceMoreAtMost`
- [x] Satır `unknown` iken gelen webhook sonucu geçerli sayılır ve yeniden gönderim yapılmaz
  - `TestUnclear_ResultWhileWaitingIsEnough`
- [x] Sorgunun hata alması, 404 dahil, "bulunamadı" sayılmaz
  - `TestUnclear_AcceptedWithoutAnAnswerIsFound`
- [x] 100 kişilik batch 50'şer kişilik sayfalarla dönse de herkes bulunur; ikinci sayfa hata alırsa kimse yeniden gönderilmez
  - `TestUnclear_AcceptedWithoutAnAnswerIsFound`, `TestLookup_ReadsAllPagesOrNothing`
- [x] Sorgu bir saat yanıt vermezse kişi `unconfirmed` olur, kampanya tamamlanır; geç gelen `delivered` düzeltir
  - `TestUnclear_AnHourWithoutAnAnswerEndsIt`
- [x] Mock provider yeniden başlayınca kimseye ikinci mesaj gitmez
  - `TestUnclear_RestartedProviderSaysItDoesNotKnow`
- [x] 500, 502 ve 504 belirsiz, bağlantı kurulamaması kesin gönderilmemiş sayılır
  - `TestSend_AnswersBecomeOutcomes`
- [x] Gönderimden sonra DB'ye 5 kez yazılamazsa gönderim belirsiz sonuca düşer ve düzelir
  - `TestUnclear_DatabaseOutageAfterTheAnswerHeals`
- [x] Normal kapanma belirsiz gönderim bırakmaz
  - `TestShutdown_LeavesNothingUnclear`
- [x] Bitişten 7 gün sonra gönderim satırları silinir, sayaçlar kalır
  - `TestCleanup_RemovesRowsAfterAWeekAndKeepsCounters`

## Comments

- Yarım kalanlar bekleme kontrolünden önce ele alınır. Sonra bakılsaydı, kanal beklemedeyken yarım kalan satırların akıbeti bekleme bitene kadar bilinmezdi.
