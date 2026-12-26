# Hata yönetimi

Type: grilling
Status: resolved
Blocked by: 01

## Question

Hatalar katmanlar arasında nasıl taşınır?

- Beklenen hataların domain'deki tipi ve HTTP koduna çevrildiği tek yer.
- Koşullu `UPDATE` satır değiştirmeyince nedenin (`stale_version`, `generation_in_progress`, `already_launched`) nasıl bulunacağı.
- Provider ve AI hatalarının sınıflandırılması (D21, §5) hangi katmandadır?
- River'a dönen hata ile işin içinde ele alınan hatanın ayrımı.
- Hatanın yalnızca bir kez loglanması, span'e nasıl yazıldığı, dışarıya sızmaması.
- Panic davranışı.

## Answer

Kararlar: D58 (yeni), D21 ve D44 (değişti). Elenen seçenekler ve ölçümler: [ADR 0031](../../../adr/0031-hata-yonetimi.md). Kod karşılığı: [design/backend.md](../../../design/backend.md), Hatalar. Kodlar: [spec §8](../../../spec.md), provider sınıfları: [spec §6](../../../spec.md).

- **Tip:** `domain.Error` tür ve kod taşır; HTTP'ye tek işleyici çevirir. Yeni kodlar: `not_editable`, `not_launchable`.
- **Satır değişmezse** aynı `domain` kontrolü yeniden çalışır, yazma tekrarlanmaz.
- **Sınıflandırma** `infrastructure`'dadır, karar `domain` ve use case'dedir. Provider sonucu Go hatası değil değerdir.
- **River'a** yalnızca yarım kalan iş hata döner.
- **Toplu hata:** Nedeni bilinen toplu ret kanalı iptal eder, nedeni tanınmayan toplu hata kanalı durdurur. Kuralı kullanıcı belirledi; webhook'la sonradan gelen toplu hataya uygulanması ve "hiç teslim yokken" koşulu bizim yorumumuzdur.
- **Bulunan açıklar:** Proxy'den gelen bir 400 kampanyayı geri alınamaz biçimde iptal edebilirdi. JSON hata metni telefon ve email taşıyabiliyordu.
