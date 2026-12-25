# 13: Belirsiz sonuç, çökme ve kapanma

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §2 (Düzgün kapanma), §6 (Belirsiz sonuç, Bitiş ve temizlik); D15, D19, D22, D41

## Ne yapılacak

Provider yanıt vermezse veya worker gönderirken ölürse sistem mesajın akıbetini öğrenir. Kimse kaybolmaz; provider destekliyorsa kimse iki mesaj almaz.

## Önce bitmesi gerekenler

- [12: Provider hataları ve Retry-After](12-provider-hatalari.md)

## Dikkat

- Worker testte gerçekten öldürülür; düzgün kapanma ayrıca denenir.

## Kabul kriterleri

- [ ] Worker şu anların her birinde öldürülür: seçimden sonra, `sending` yazıldıktan sonra, provider kabul ettikten sonra, sonuç yazılırken. Hepsinde kampanya tamamlanır ve herkes tam bir mesaj alır
- [ ] Provider yanıt verip Postgres yazması engellenmişken worker öldürülünce sonuçlar Valkey'deki kopyadan yazılır, provider'a sorulmaz
- [ ] Aynı durumda kopya da yoksa provider'a sorulur; kopyanın yokluğu tekrar gönderim başlatmaz
- [ ] Valkey kapalı veya yavaşken gönderim hızı düşmez ve herkes tam bir mesaj alır
- [ ] Önceki denemenin kopyası yeni denemenin sonucu olarak kullanılmaz
- [ ] Yeniden başlayan iş `sent` kişiler için provider'a hiç istek atmaz
- [ ] Çökmeden sonra kanal en geç 2 dakikada gönderime devam eder
- [ ] Provider kabul edip yanıt vermezse sorguyla `sent` olur ve ikinci mesaj gitmez
- [ ] Sorgu kapalı, tekilleştirme açıkken tekrar gönderim ikinci teslimat oluşturmaz
- [ ] İkisi de kapalıyken olası çift gönderim metrikte sayılır ve en fazla 2 tekrar yapılır
- [ ] Sorgunun hata alması "bulunamadı" sayılmaz
- [ ] 500, 502 ve 504 belirsiz, bağlantı kurulamaması kesin gönderilmemiş sayılır
- [ ] Gönderimden sonra DB'ye 5 kez yazılamazsa gönderim belirsiz sonuca düşer ve düzelir
- [ ] Normal kapanma belirsiz gönderim bırakmaz
- [ ] Bitişten 7 gün sonra gönderim satırları silinir, sayaçlar kalır
