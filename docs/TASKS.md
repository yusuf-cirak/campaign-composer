# İş listesi

Sıra bağımlılığa göredir. Her iş, testi geçince biter. Ayrıntılar [SPEC.md](SPEC.md) dosyasındadır.

| # | İş | Bağımlı | Bitti sayılır |
|---|---|---|---|
| 1 | **Bifrost denemesi** | - | Opus 5.6'da JSON şeması ve stream birlikte çalışır, token sayısı döner, sahte 500 yanıtında tek istek çıkar. Başarısızsa LiteLLM |
| 2 | **İskelet** | - | `docker compose up` bütün servisleri açar; migration, `/livez` ve `/readyz` çalışır; dört modülün iskeleti ve sınır testi vardır, bilerek yapılan yasak import veya başka şemaya SQL sorgusu testi düşürür; `make test` boş testle geçer ve container bırakmaz |
| 3 | **Seed ve katalog** | 2 | 10.000 müşteri yüklenir, D25'teki kitle sayıları SQL ile doğrulanır |
| 4 | **Kural doğrulama ve SQL** | 3 | Örnek İstanbul kuralı beklenen kişileri seçer, geçersiz ve kötü niyetli kurallar reddedilir |
| 5 | **LLM katmanı** | 1, 2 | Interface, Bifrost ve mock hali; bütçe ayırma, retry ve `request_key` testleri |
| 6 | **Kural ve içerik çağrıları** | 4, 5 | Mock LLM ile uçtan uca taslak oluşur, bütün çıktı kontrolleri test edilir |
| 7 | **Kampanya API'si ve SSE** | 6 | Oluşturma, düzenleme, sürüm çakışması, sahiplik, istek limiti ve yeniden bağlanma testleri |
| 8 | **Mock provider** | 2 | Limit, iki `Retry-After` formatı, tekilleştirme, sorgu ve senaryo testleri |
| 9 | **Başlatma ve hazırlama** | 4, 7 | Çift başlatma ve çift teslim testleri |
| 10 | **Gönderim döngüsü** | 8, 9 | 5 worker ile limit aşılmaz, izin değişimi `skipped` olur, sayaçlar tutar |
| 11 | **Hatalar ve belirsiz sonuç** | 10 | Worker'ı gönderim ortasında öldüren test dahil D21 ve D22'nin her satırı test edilir |
| 12 | **Arayüz: oluşturma ve düzenleme** | 7 | Akan metin, üç kart, uyarılar, email önizlemesi |
| 13 | **Arayüz: canlı takip** | 10, 12 | 5.000 mesajlık kampanya canlı izlenir, sekme yenilenince durum korunur |
| 14 | **Gözlemlenebilirlik** | 11 | Dashboard kendiliğinden yüklenir, bir kampanyanın izi uçtan uca görünür |
| 15 | **Eval** | 6 | `make eval` üç modelde çalışır; güvenlik %100, kural en az %90 |
| 16 | **Teslim** | hepsi | Temiz makinede kurulum denenir; `README.md` ve taranmış `ai-sessions/` hazırdır |

**Paralel yürüyebilenler:** 1 ile 2; sonra 3, 5 ve 8; sonra 9 ile 12.
