# Web iskeleti ve sahte API

Type: task
Status: resolved
Blocked by: 08

## Question

`web/` altında ekranların üzerine kurulacağı temel: yığın, tema, API sözleşmesi, sahte API, canlı bağlantı ve testler. Tarayıcıda iki sayfa açılır ve senaryo seçilebilir; ekranların içi sonraki ticket'larda dolar.

**Kaynak:** D46, D47, D49, D52, D53; spec §7, §8; [frontend.md](../../../design/frontend.md)

## Dikkat

- `GET /api/campaigns/:id` yanıtının alanları spec'te yok. Ekran kodundan önce alanlar ve 409 kodları önerilir, kullanıcı onaylar, spec §8'e yazılır. `state` olayı aynı yanıttır.
- Sahte API'nin ayrı bir iş kuralı yoktur; senaryolar hazır durum dizileridir.
- Bu ticket seçilen araçların birlikte çalıştığını da sınar. Container'da Vitest, Chromium ve MSW çalışmazsa durulur ve D53 yeniden konuşulur.

## Senaryolar

Adres satırından `?senaryo=` ile seçilir, yalnızca geliştirme derlemesinde vardır:

- **Hazırlık:** sorunsuz yazım, desteklenmeyen koşul, 0 kişi, uzun SMS, içerik hatası, kural hatası, reddedilen istek, yazım yarıda kalıp baştan başlama.
- **Takip:** hazırlanıyor, sürüyor, 429, 503, 401 ile durma, sistemin durdurması, kullanıcının durdurması, sonuç bekleyen, doğrulanamayan, tek kanal, alıcı hazırlama hatası.
- **Ortak:** bağlantı kopması, 502, susan bağlantı, eski `version`, başka sekmede değişiklik, boş ve uzun geçmiş.

## Kabul kriterleri

- [x] Yanıtın alanları ve 409 kodları kullanıcı onayıyla spec §8'dedir; Zod şemaları onunla aynıdır
- [x] `/` ve `/campaigns/$id` açılır, bilinmeyen adres ve 404 kampanya kendi mesajını gösterir
- [x] Tema D49'daki renkleri anlamlarıyla adlandırır; Geologica uygulamanın içinden yüklenir, `ğ ş ı İ ₺` doğru görünür
- [x] Canlı bağlantı D52'yi uygular; 502 sonrası deneme, üçüncü denemeden sonra API'ye geçiş, susan bağlantı, gizli sekme ve eski yanıtın yeniyi ezmemesi testle kanıtlanır
- [x] Şemaya uymayan yanıtta son doğru veri kalır ve hata görünür
- [x] Testler container'daki gerçek tarayıcıda geçer; container sonunda silinir
- [x] Üretim derlemesinde MSW ve senaryo seçici bulunmaz

## Answer

Kod `web/` altındadır. Açmak için: `cd web`, `npm ci`, `npm run dev`. Senaryo sol alttaki kutudan veya `?senaryo=` ile seçilir. `npx vite --mode api` sahte API yerine gerçek backend'e (8080) bağlanır.

- **Test:** `docker build --target test -t scc-web-test web` ve `docker run --rm scc-web-test`. 43 test container'daki Chromium'da geçti.
- **Eski yanıt testi** hatayı gerçekten yakalar: istek iptali koddan çıkarılınca eski yanıt ekranı ezdi ve test kırıldı.
- **Tarayıcı denemesinde bulunup düzeltilenler:** Sunucu yanıt vermezken ilk açılışta ekran boş kalıyordu; hata mesajı sayfa düzeninin dışında çıkıyordu.
- **Son hal:** Reddedilen, alıcıları hazırlanamayan ve sonuç bekleyeni kalmayan tamamlanmış kampanyada bağlantı kapanır. Kural hatasında açık kalır, çünkü **Tekrar dene** aynı kampanyayı sürdürür.

Sınırlar:

- `Last-Event-ID` başlığı MSW'ye ulaşmıyor. Sunucunun yalnızca eksik parçaları yollaması gerçek backend'le sınanır.
- Değiştiren istekler sahte API'de durumu değiştirmez, yalnızca yanıt döner. Senaryoların bu istekleri nasıl sürdüreceği 10-12 numaralı ticket'larda eklenir.
- Sayfaların içi geçicidir, yalnızca bağlantıyı gösterir.
- Bağlantı süreleri testte kısaltıldı; gerçek süreler ölçülmedi.

## Comments

### Araç denemesi (26 Aralık 2026)

- React 19.3, Vite 8.4, Vitest 5.1, MSW 3.0.13, Zod 4.6, Base UI 1.10 ve Tailwind 4.3 container'da birlikte çalıştı. Üç test geçti: MSW üzerinden `fetch`, kopan `EventSource`'un yeniden bağlanması, Base UI penceresinde odağın **Vazgeç**'te başlaması.
- `node:24-slim` ve yalnızca Chromium headless shell yetti. İmaj, paketler dahil gzip ile 518 MB; resmi Playwright imajı 997 MB iner. Testler container açılışı dahil 7,6 saniye sürdü.
- TypeScript 7.1, MSW 3'te `onUnhandledRequest` seçeneğinin `StartOptions` tipinde olmadığını buldu. Kalıcı kodda güncel seçenek kullanılır.

### API sözleşmesi

Kullanıcı 26 Aralık 2026'da onayladı. Alanlar, 409 kodları ve yeni kolonlar (`channels`, `recipient_counts`, `email_content`, `rejection_reason`, `failure_code`) [spec](../../../spec.md) §3 ve §8'dedir.
