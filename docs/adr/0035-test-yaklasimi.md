# Go testleri container'da koşar, gerçek servisler taklit edilmez

`make test` hangi ortamda koşar, yarış ve çökme nasıl üretilir?

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D62 ve D28.

## Elenen seçenekler

- **Go testlerini doğrudan makinede koşmak (önceki karar):** Windows'ta `-race` C derleyicisi ister ve sürece SIGTERM yollanamaz. Postgres container'ı ile saat farkı 265 ms ölçülmüştü, hız testlerini yanıltır.
- **Uçtan uca testte Playwright:** Kullanıcı yalnızca Docker bağımlılığını kabul etti. Uçtan uca test HTTP ve SSE ile konuşan bir Go programıdır.
- **Uçtan uca testi `make test` içinde koşmak:** Bütün servisleri açar ve gerçek ayarla çökme yaklaşık 80 saniye sürer. Ayrı komut `make test`'i kısa tutar.
- **Postgres, Valkey veya River'ı taklit etmek:** Taklit, kilitleri ve koşullu `UPDATE`'i göstermez; test yanlış yere güven verir.
- **Bütün testlere tek veritabanı:** Testler paralel koşamaz, biri diğerinin satırını görür.
- **Yarışı tekrar sayısına bırakmak:** Hata bazen çıkar, bazen çıkmaz.
- **Koda "burada öl" noktaları koymak:** Üretim koduna test kodu girer.
- **Sürekli mutasyon aracı ve kapsama hedefi:** Yüzde, kritik korumanın sınandığını göstermez. Beş korumanın bir kez bilerek bozulması doğrudan gösterir.

## Ölçümler

27 Aralık 2026, atılacak kodla, tek çalıştırma. 24 çekirdek, Docker Desktop.

| Deneme | Sonuç |
|---|---|
| `golang:1.27` container'ında `-race` | Bilerek yazılan yarışı buldu |
| Aynı container'da SIGTERM | Sürece ulaştı |
| Aynı container'dan Postgres ile saat farkı | 0,02 ms |
| Test container'ından Docker soketiyle Postgres açmak | 2,7 saniye |
| Bilerek bırakılan container | 14 saniye sonra silinmişti (Ryuk) |
| Şablondan veritabanı kopyalama, 15 boş tablo | 28-55 ms; aynı anda 20 kopya 408 ms |
| Aynısı, 10.000 müşteri ve 300.000 olay, 70 MB | 111-115 ms |
| Öldürülen River işinin dönmesi (1 sn zaman aşımı, 2 sn kurtarma) | 16,4 ve 18,2 saniye |
| Kilidi test tutar, iki `UPDATE` bekler, kilit bırakılır | 20 yarışın 20'sinde tek kazanan |

- River'ın lider süresi sabit 15 saniyedir (v0.51.3 kaynağından); çökme testi bundan hızlı olamaz.
- Kilitle yarış üretmek Postgres'in kendi yöntemidir: [isolationtester](https://github.com/postgres/postgres/blob/master/src/test/isolation/README) adımları belirli sırayla çalıştırır ve bekleyen oturumu `pg_locks` ile anlar.

**Sonradan değişti:** Gerçek ayarla çökme artık `make test-e2e` içindeki senaryo koşusuyla sınanır (D62, [ADR 0036](0036-senaryo-modu.md)).

**Denenmedi:** Linux ve macOS'ta Docker soketi; uygulamanın kendi testleri.

**Sonradan değişti (29 Aralık 2026):** `make test` 287 saniye sürüyordu; uçtan uca testlerin süreleri toplamı 454 saniyeydi ve arka arkaya koşuyorlardı. Zamanın çoğu işlemciye değil sıraya gidiyordu: uçtan uca koşular tek ortamı bekliyor, uzun Go testleri 12'lik kuyruğa geç giriyordu. Uçtan uca testler dört ortama bölündü, Go testlerinin sınırı 24 oldu ve `make check` hepsini birlikte koşuyor.

- **Uzun testleri kısaltmak veya silmek:** Seçilmedi. En uzun ikisi gerçek süreleri bekler (AI sessizliği 105 saniye, boş duran sistem 1 dakika); kısaltılırsa sınanan söz değişir.
- **Uçtan uca koşuları tek ortamda aynı anda koşmak:** Seçilmedi. Koşu, süren başka kampanya varken başlamaz ve arızalar öbür testleri bozar.

**Sonradan değişti (30 Aralık 2026):** Uçtan uca testi `make test` dışında tutmanın nedeni süreydi. Testler aynı anda koşmaya başlayınca bu neden kalktı: `make test` 291, her şeyi koşan `make check` 290 saniye sürüyordu. `make check` kaldırıldı, `make test` artık linter ve uçtan uca testlerle birlikte her şeyi koşuyor. Bedeli bellektir: yaklaşık 7 GB. Yeterli belleği olmayan makinede parçalar tek tek koşulur (`make test-go`, `make test-web`, `make test-e2e`).

**Hız şartı kaldırıldı (30 Aralık 2026):** Her şey aynı anda koşunca süre ölçen testler sağlam kodda kaldı: takılan Valkey testi 6 saniye bekliyordu, 6,3 ölçtü.

- **Yalnızca sınırları büyütmek:** Seçilmedi. Daha yavaş bir bilgisayarda aynı sorun geri gelir. Sınır yerine davranış sınanır: küçük kampanya bittiğinde büyüğün bekleyeni vardır, takılan sekme varken öbürü güncelleme almayı sürdürür.
- **Bedeli:** Yavaşlama artık testi düşürmez. Örneğin 10.000 müşterinin hazırlanması dakikalara çıkarsa bunu yalnızca log gösterir.
