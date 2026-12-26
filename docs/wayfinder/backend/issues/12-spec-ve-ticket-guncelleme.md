# Spec ve uygulama ticket'larını güncelleme

Type: task
Status: resolved
Blocked by: 01, 02, 03, 04, 05, 06, 07, 08, 09, 10, 11

## Question

Kararlar uygulamaya hazır hale getirilir:

- `docs/spec.md`, `DECISIONS.md`, ADR'lar, `GLOSSARY.md`, `CLAUDE.md` ve akış haritası birbiriyle çelişmez.
- `docs/design/backend.md` klasörleri, kuralları ve üç örnek akışı gösterir.
- `docs/issues/` altındaki ticket'ların kabul kriterleri yeni kararlara uyar.
- Frontend'de değişecekler için ticket açılır.

## Answer

Spec, kararlar, sözlük, `CLAUDE.md`, `backend.md`, bütün uygulama ticket'ları ve akış haritası birbiriyle karşılaştırıldı. ADR'larda yalnızca eski terimler ve bağlantılar tarandı. Yeni karar alınmadı.

**Düzeltilen çelişkiler:**
- Ticket 14, 20'de yazılan iptali sınıyordu. İki kriter 20'ye taşındı.
- Ticket 19, 11 ve 12'de yazılan izin değiştiriciyi ve STOP'u sınıyordu. Kriter 12'ye taşındı, 12 artık 11'i bekler.
- Ticket 10, donup uyanan işin sonucunu "yazılmaz" diyordu; D19 ve spec yalnızca hâlâ `sending` olan satırların yazıldığını söyler.
- `GET /api/meta` bir yerde model döndürüyordu, yanıt tanımında yoktu ve `api` modeli bilmez. Model çıkarıldı.
- D25 İstanbul örneği için "yaklaşık 1.000" diyordu, spec ve ticket 03 tam sayı ister. 1.000 oldu.
- nginx'in iki kuralı hiçbir kabul kriterinde yoktu, 02'ye eklendi.
- `backend.md`'de `cmd/eval`, `contract` ve `test` klasörleri yoktu.
- Atlanma nedenleri arasında kapalı adres eksikti.
- `channel_stopped` olayı `channel_paused` oldu; kanal bekler, durdurulmaz.
- Akış haritası bütçeyi API'ye ayırtıyordu, ayıran worker'dır.

**Yeni ticket'lar:** [22](../../../issues/22-web-testleri-jsdom.md) ve [23](../../../issues/23-web-yeni-sozlesme.md). İkisi de backend istemez. 02, 22'yi; 04, 23'ü bekler.
