# Belirsiz sonuçta son sözü provider söyler

Retry davranışı hata türüne göre değişir. Mesajın gidip gitmediği bilinmiyorsa sırayla Postgres'e, Valkey'deki sonuç kopyasına ve provider'a bakılır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D21, D22.

## Değerlendirilip eklenmeyenler ve sonuçları

- Provider kesintisini deneme hakkı yakmadan beklemek: eklenmedi. Uzun kesintide kişiler 5 denemeyi tüketip `failed` olabilir.
- Mesaja 24 saatlik son kullanma süresi: eklenmedi. Kanal uzun süre duraklarsa mesaj geç gidebilir.
- Art arda gelen 400 yanıtlarında kanalı durdurmak: eklenmedi. Bozuk istek üretirsek birçok kişi `failed` olabilir.

## Elenen seçenekler

- Cache'i tek koruma yapmak: cache silinirse gitmiş mesaj "gitmedi" görünür ve ikinci kez gider. Bu yüzden Valkey'deki kayıt yalnızca varsa kanıt sayılır.
- Sonucu yalnızca Postgres'e yazmak (önceki tasarım): Provider yanıt verip Postgres yazması başarısız olursa sonuç kaybolur. Provider sorgu desteklemiyorsa bu çift mesaja yol açabilir.
- Kopyayı `message_id` ile saklamak: tekrar denemede kimlik aynı kaldığı için eski denemenin sonucu yenisinin sanılabilir. Anahtar `batch_id`'dir.
- Valkey yazmasını beklemek: Valkey yavaşlarsa gönderim de yavaşlar.

## Kopyanın kapatmadığı an

İstek yoldayken, yanıt gelmeden çökülürse sonuç hiçbir yere yazılmamıştır. Goroutine yazmayı bitirmeden süreç ölürse de kopya oluşmaz. İki durumda da provider'a sorulur.
