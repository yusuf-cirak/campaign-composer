# AI üretimi River işidir, canlı metin Valkey'den akar

AI yanıtı parası ödenmiş bir sonuçtur ve bir süreç çöktü diye kaybolmamalıdır. Bu yüzden AI'ı River işi olarak `worker` çağırır, `api` yalnızca iletir. Aradaki akışı Valkey taşır, kalıcı sonuç Postgres'tedir.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D26, D27.

## Elenen seçenekler

- AI'ı `api` içinde çağırmak (ilk tasarım): `api` çökünce üretim kaybolur, kampanya `failed` olur ve pazarlamacı ikinci kez ücret doğurur. "River'ın tekrarı para yakar" gerekçesi yetersizdi, çünkü çağrı sayısını kendi satırımızda sınırlayabiliriz.
- Taslağı Postgres'e yarım saniyede bir yazmak: ek servis gerektirmez. Ama metin daha büyük parçalarla gelir ve kısa ömürlü akış için ana veritabanına sürekli yazılır.
- Postgres `LISTEN/NOTIFY`: mesaj saklamaz. Bağlantısı kopan ekran aradaki metni kaçırır.
- Valkey pub/sub: aynı nedenle elendi. Valkey Stream geçmişi tuttuğu için ekran son aldığı parçadan devam eder.
- Yanıtı yalnızca Valkey'de saklamak: Valkey yeniden başlarsa parası ödenmiş sonuç kaybolur.

## Geç yazılan iş sonucu

River sonucu yazarken işin kaçıncı deneme olduğuna bakmaz. Bir worker Postgres'i 60 saniyeden uzun göremezse geç yazdığı hata, başka worker'da süren AI çağrısını bitiriyor ve ödenmiş yanıt atılıyordu (28 Aralık 2026'da gerçek bağlantı kopmasıyla üretildi, 5/5). Üretimin başlangıç saatine bakmak seçildi (D27). Elenenler:

- Kabul edip yazmak: nadirdir, ama pazarlamacı başarısız kampanya görür ve iki çağrının parası gider.
- Bütün işlerde deneme numarasını kontrol etmek veya `river_job` üzerine trigger yazmak: gönderim ve webhook zaten toparlanıyor; kazancı az, her River sürümünde yeniden denenmesi gerekir.
- Fazladan denemenin işi hatasız bitirmesi: ikinci worker da çökerse kaydedilmiş yanıta bakacak iş kalmaz. Bunun yerine iş, süre dolunca yeniden çalışmak üzere ertelenir.

## Başkaları nasıl yapıyor

- [OpenAI background mode](https://developers.openai.com/api/docs/guides/background): üretim bağlantıdan bağımsız sürer, istemci son sıra numarasından devam eder.
- [Vercel resumable-stream](https://github.com/vercel/resumable-stream): üretici akışı sonuna kadar tamamlar, yeniden bağlanana parçaları Redis üzerinden yollar.

## Bedeli

Bir servis daha çalışır. Valkey'in kurtarabildiği an kısadır: AI yanıtı bitmiş, ama henüz Postgres'e yazılmamışsa. Yarım kalan yanıt Valkey'de dursa da geçerli JSON olmadığı için AI yeniden çağrılır.
