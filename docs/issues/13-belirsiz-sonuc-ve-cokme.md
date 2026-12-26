# 13: Belirsiz sonuç, çökme ve kapanma

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §2 (Düzgün kapanma), §6 (Belirsiz sonuç, İptal ve bitiş); D15, D19, D22, D41, D55

## Ne yapılacak

Provider yanıt vermezse veya worker gönderirken ölürse sistem mesajın akıbetini öğrenir. Kimse kaybolmaz; provider sorgusu çalışırken kimse iki mesaj almaz.

## Önce bitmesi gerekenler

- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)

## Dikkat

- Worker testte gerçekten öldürülür; düzgün kapanma ayrıca denenir.

## Kabul kriterleri

- [ ] Worker şu anların her birinde öldürülür: seçimden sonra, `sending` yazıldıktan sonra, provider kabul ettikten sonra, sonuç yazılırken. Hepsinde kampanya tamamlanır ve herkes tam bir mesaj alır
- [ ] Provider yanıt verip Postgres yazması engellenmişken worker öldürülünce kabul Valkey'deki kayıttan yazılır, provider'a sorulmaz
- [ ] Aynı durumda kayıt da yoksa provider'a sorulur; kaydın yokluğu tekrar gönderim başlatmaz
- [ ] Valkey kapalı veya yavaşken gönderim hızı düşmez ve herkes tam bir mesaj alır
- [ ] Önceki denemenin kabul kaydı yeni deneme için kullanılmaz
- [ ] Yeniden başlayan iş `provider_sent` ve kesinleşmiş kişiler için provider'a hiç istek atmaz
- [ ] Çökmeden sonra kanal en geç 2 dakikada gönderime devam eder; bu test gerçek ayarlarla `make test-e2e` içinde koşar
- [ ] Provider kabul edip yanıt vermezse `batch_id` sorgusuyla `provider_sent` olur ve ikinci mesaj gitmez
- [ ] İki sorguda da bulunmayan mesaj en fazla 2 kez yeniden gönderilir ve olası çift gönderim metrikte sayılır
- [ ] Satır `unknown` iken gelen webhook sonucu geçerli sayılır ve yeniden gönderim yapılmaz
- [ ] Sorgunun hata alması, 404 dahil, "bulunamadı" sayılmaz
- [ ] 100 kişilik batch 50'şer kişilik sayfalarla dönse de herkes bulunur; ikinci sayfa hata alırsa kimse yeniden gönderilmez
- [ ] Sorgu bir saat yanıt vermezse kişi `unconfirmed` olur, kampanya tamamlanır; geç gelen `delivered` düzeltir
- [ ] Mock provider yeniden başlayınca kimseye ikinci mesaj gitmez
- [ ] 500, 502 ve 504 belirsiz, bağlantı kurulamaması kesin gönderilmemiş sayılır
- [ ] Gönderimden sonra DB'ye 5 kez yazılamazsa gönderim belirsiz sonuca düşer ve düzelir
- [ ] Normal kapanma belirsiz gönderim bırakmaz
- [ ] Bitişten 7 gün sonra gönderim satırları silinir, sayaçlar kalır
