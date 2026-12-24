# 13: Belirsiz sonuç, çökme ve kapanma

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §2 (Düzgün kapanma), §6 (Belirsiz sonuç, Bitiş ve temizlik); D19, D22

## Ne yapılacak

Provider yanıt vermezse veya worker gönderirken ölürse sistem mesajın akıbetini öğrenir. Kimse kaybolmaz; provider destekliyorsa kimse iki mesaj almaz.

## Önce bitmesi gerekenler

- [12: Provider hataları ve Retry-After](12-provider-hatalari.md)

## Dikkat

- Worker testte gerçekten öldürülür; düzgün kapanma ayrıca denenir.

## Kabul kriterleri

- [ ] Worker provider çağrısı sırasında öldürülünce kampanya yine tamamlanır, herkes tam bir mesaj alır
- [ ] Provider kabul edip yanıt vermezse sorguyla `sent` olur ve ikinci mesaj gitmez
- [ ] Sorgu kapalı, tekilleştirme açıkken tekrar gönderim ikinci teslimat oluşturmaz
- [ ] İkisi de kapalıyken olası çift gönderim metrikte sayılır ve en fazla 2 tekrar yapılır
- [ ] Sorgunun hata alması "bulunamadı" sayılmaz
- [ ] 500, 502 ve 504 belirsiz, bağlantı kurulamaması kesin gönderilmemiş sayılır
- [ ] Gönderimden sonra DB'ye 5 kez yazılamazsa gönderim belirsiz sonuca düşer ve düzelir
- [ ] Normal kapanma belirsiz gönderim bırakmaz
- [ ] Bitişten 7 gün sonra gönderim satırları silinir, sayaçlar kalır
