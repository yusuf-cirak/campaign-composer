# Frontend: ekranların istediği veri

Bu dosya her ekranın backend'den istediği veriyi ve spec'teki eksikleri tutar. API'nin tek kaynağı [spec.md](../spec.md)'dir. Ekran davranışı: [Ekranların durumları ve akışı](../wayfinder/frontend/issues/01-ekran-durumlari.md).

## `/`

| Veri | Neden |
|---|---|
| Örnek istekler (`GET /api/meta`): kısa başlık ve tam metin | Tıklanınca kutuyu doldurur, göndermez |
| İstek, `created_at`, kanallar | Kampanyanın adı yoktur; satırı bunlar tanıtır |
| Kanal başına hedef, yalnızca alıcıları hazırlanmış kampanyada | Listede kampanyanın büyüklüğü |
| 422 `test_mode_example_only` | Yazılan metin kalır, altında açıklama ve örnekler görünür |
| Kampanya durumu | Listedeki durum adı |
| Durdurulmuş kanal var mı, en yakın karar süresinin bitişi | "Karar bekliyor" ve listenin başına alma |
| Eski kampanyanın isteği | Reddedilen veya başarısız istekle kutuyu doldurma |

## `/campaigns/$id`, hazırlık

| Veri | Neden |
|---|---|
| Durum, `version`, süren üretimin ID'si ve türü | Hangi kartın beklendiğini yazmak, düğmeleri kapatmak |
| Son üretimin durumu, hata nedeni, ID'si ve türü | Hatayı doğru kartta göstermek ve **Tekrar dene** |
| Kuralın Türkçe cümlesi, `everyone` bilgisi | Kitle kartı ve başlatma uyarısı |
| İstek | Sayfa başlığı |
| Kart başına 2 örnek talimat (`GET /api/meta`) | Tıklanınca talimat kutusunu doldurur |
| 422 `test_mode_example_only` | Talimat kutusunda kalan metnin altında açıklama ve örnekler |
| Farklı kişi sayısı | Kitle kartında ve başlatma penceresinde: "3.000 SMS, 5.000 email, 6.200 farklı kişi" |
| Kanal başına kişi sayısı, nedene göre kapalı adres sayısı, `include_blocked` | Kitle ve Kontrol adımları, başlatma penceresi |
| Desteklenmeyen koşullar ve onay durumu | Onay ve başlatma uyarısı |
| Seçili kanallar; kapalı kanalın saklanan metni | Kanal geri açılınca metni göstermek |
| Metinler, ret metni, alan başına doğrulama hataları ve uyarıları | Canlı yazım, Mesajlar ve Kontrol adımları |
| Email düğmesinin adresi (`button_url`) | Kesin email önizlemesinde düğmenin altında; pazarlamacı bağlantının nereye gittiğini başlatmadan görür |

## `/campaigns/$id`, takip

| Veri | Neden |
|---|---|
| Kampanya durumu, `failed` ise nedeni | Alıcı hazırlama hatası |
| Kanal durumu, `paused_at`, durduran, durdurma nedeni, etkilenen kişi, karar süresinin bitişi | Karar kutusu; Durdur, Devam et ve Bitir |
| Bekleme nedeni ve bitişi | 429, 503 ve reddedilen anahtar için geri sayım |
| `server_time` | Geri sayımlar ve geç gelen eski durumu atmak |
| Farklı kişi sayısı, hazırlama anında sabitlenmiş | Takip başlığındaki hedef |
| Spec §7'deki sayılar ve nedenler | Takip görünümü ve Bitir penceresindeki kalan kişi sayısı |
| Başlatılan kural ve metinler | Salt okunur bölüm |

## Spec'te açık kalanlar

Yok. Yanıtın alanları, neden kodları ve 409 kodları spec §8'dedir. Backend'de yapılacaklar: [backend-notes.md](backend-notes.md).
