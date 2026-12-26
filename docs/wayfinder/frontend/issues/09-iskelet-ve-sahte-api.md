# Web iskeleti ve sahte API

Type: task
Status: open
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

- [ ] Yanıtın alanları ve 409 kodları kullanıcı onayıyla spec §8'dedir; Zod şemaları onunla aynıdır
- [ ] `/` ve `/campaigns/$id` açılır, bilinmeyen adres ve 404 kampanya kendi mesajını gösterir
- [ ] Tema D49'daki renkleri anlamlarıyla adlandırır; Geologica uygulamanın içinden yüklenir, `ğ ş ı İ ₺` doğru görünür
- [ ] Canlı bağlantı D52'yi uygular; 502 sonrası deneme, üçüncü denemeden sonra API'ye geçiş, susan bağlantı, gizli sekme ve eski yanıtın yeniyi ezmemesi testle kanıtlanır
- [ ] Şemaya uymayan yanıtta son doğru veri kalır ve hata görünür
- [ ] Testler container'daki gerçek tarayıcıda geçer; container sonunda silinir
- [ ] Üretim derlemesinde MSW ve senaryo seçici bulunmaz
