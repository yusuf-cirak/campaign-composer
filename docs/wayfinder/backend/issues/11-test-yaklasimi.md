# Test yaklaşımı

Type: grilling
Status: open
Blocked by: 01, 04, 09

## Question

Hangi davranış hangi testle kanıtlanır?

- Domain birim testleri, use case testleri, gerçek Postgres ve Valkey ile entegrasyon, süreçleri öldüren testler.
- Clean architecture repository'yi taklit etmeyi kolaylaştırır; `CLAUDE.md` gerçek Postgres ister. Taklit nerede yasaktır?
- Container'lar: paket başına mı, ortak mı? Testler birbirini nasıl etkilemez?
- Yarışları rastlantıya bırakmadan üretme; bekleme sürelerini kısaltma.
- D28 ve spec §12'deki her durumun test karşılığı.

"River, Fiber ve loglama araçlarının doğrulanması" araştırmasından gelenler:

- Go Windows'ta, Postgres Docker'da çalışınca 265 ms saat farkı turlara yaklaşık 1 saniye ekledi. Aynı saatte ortanca 22 ms'dir. Testler container içinde mi çalışsın, yoksa `FetchPollInterval` mı kısaltılsın?
- Çökme testi gerçek ayarlarla 80 saniyeye yakın sürer; test ayarları kısaltılmalıdır.

"Clean architecture'ın klasör ve katman yapısı" kararından gelenler:

- `JobCompleteTx` çağıran kayıt metotları yalnızca gerçek bir River worker'ı içinde çalışır; testleri buna göre kurulur.
- Katmanların import yönünü denetleyen test: izin tablosu `docs/design/backend.md` içindedir.
