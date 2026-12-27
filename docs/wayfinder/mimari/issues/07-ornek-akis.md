# Yeni yapının bir akışta denenmesi

Type: prototype
Status: resolved
Blocked by: 03, 04, 06

## Question

Seçilen yapı en zor akışta gerçekten daha okunur mu?

Hazırlama ve tur sonucu akışları atılacak bir branch'te yeni yapıyla yazılır. Kullanıcı bugünkü koda karşı okur. Mevcut gönderim ve yarış testleri geçmelidir; tur başına sorgu sayısı artmamalıdır, süre bugünküyle karşılaştırılır.

Transaction provider'a kesin onay burada verilir. Beğenilmezse `updateFn` düzeninde kalınır, yalnızca kurallar `domain`'e taşınır.

Kod görülürken karara bağlanacaklar (öneriler onaylanmadı):

- **Dışarıya yazma:** Transaction'ın içindeki kod, dıştaki store'u ve provider'ı göremeyen düz bir fonksiyon mu olur? Öneri: evet.
- **Kilit sırası ve kapanış:** D55 sırasını bozan adımı ve kapanışa bakmadan biten transaction'ı çalışırken transaction'ın kendisi mi reddeder? Öneri: evet.
- **Zincirin sonu:** "İşi bitir, bekleyene bak, sonrakini ekle" tek adım mı kalır (`ContinueChain`)? Öneri: evet, sıra bozulunca kişi işsiz kalıyor (ADR 0028).
- **Olay ve sayaç bildirimi:** Commit'ten sonraki log ve metrikleri, `Transact` başarıyla dönünce use case mi yazar? Öneri: evet.

## Prototype

Kod `prototype/transaction-provider` branch'indedir; atılacaktır, birleştirilmez.

- **Testler:** Bütün backend testleri ve lint geçti. Store'u doğrudan çağıran üç test use case'e bağlandı.
- **Sorgu:** Tur sonucunu yazan transaction'daki sorgu sayısı yedi durumda da bugünküyle aynıdır (duruma göre 11-14).
- **Süre:** Üç dönüşümlü ölçümde p50 bugün 5,46-5,98 ms, prototipte 5,44-5,88 ms. p90 bugün 6,84-7,04 ms, prototipte 7,09-7,28 ms. Her ölçüm 245 turdur.
- **Korumalar:** Kilit sırasını bozan adım, kanalı yazılmayan gönderimler, bittiği halde açık bırakılan kanal ve kampanyasına bakılmayan kapanış, transaction'ı geri aldırır. Dördü de testle denendi.
- **Dikkat:** Sıradaki işi bulan sorguda `OFFSET 0` gereklidir. Onsuz Postgres aynı kontrolü iki kez çalıştırdı ve sorgu 1,6 ms yerine 2,9 ms sürdü.

## Answer

Kullanıcı 27 Aralık 2026'da çalışan kodu ve ölçümleri görüp beş öneriyi de onayladı. [Transaction'ı kimin yönettiği](04-transaction-yonetimi.md) kararı artık kesindir.

- **Transaction provider:** Birçok nesneyi değiştiren `delivery` akışları `store.Transact(ctx, func(tx Tx) error)` kullanır. Tek adımda kaydedilenler tek metotla kalır. D38'in "use case transaction görmez" maddesi buna göre değişir.
- **Düz fonksiyon:** Transaction'ın gövdesi, store'u ve provider'ı göremeyen bir paket fonksiyonudur. Ne değiştiğini küçük bir struct ile döndürür; struct her denemede baştan kurulur.
- **Çalışma anında koruma:** Transaction, D55 sırasını bozan adımı ve eksik kapanış kontrolünü reddeder, hiçbir şey yazılmaz.
- **Zincirin sonu:** `ContinueChain` tek adımdır: işi bitirir, bekleyene bakar, sonrakini ekler (ADR 0028).
- **Log ve metrik:** `Transact` başarıyla dönünce use case yazar.

**Bedeli:** Test dışı kod net yaklaşık 600 satır arttı. Bir kısmı geçicidir, çünkü taşınmayan akışlar eski yardımcıları kullanıyor.

**Ölçülmeyen:** Hazırlama akışının sorgu sayısı ve süresi bugünküyle karşılaştırılmadı, yalnızca testleri geçti. Bu akış taşınırken ölçülür.
