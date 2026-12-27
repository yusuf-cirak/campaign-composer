# Taşıma sırası ve testlerin yeri

Type: grilling
Status: resolved
Blocked by: 07

## Question

Kod onaylanan yapıya hangi adımlarla taşınır?

- Hangi akış önce taşınır ve her adımın sonunda testler nasıl geçer durumda kalır?
- Eski yardımcılar ile yeni `Tx` adımları ne kadar süre yan yana durur, ne zaman silinir?
- Taşınan her akışın sorgu sayısı ve süresi bugünküyle nasıl karşılaştırılır? Hazırlama akışı henüz ölçülmedi.
- Kararlar `postgres`'ten çıkınca hangi süreç testleri birim testine dönüşür, hangileri gerçek Postgres ile kalır?

Başlangıç noktası `prototype/transaction-provider` branch'idir; kod oradan birleştirilmez, yeniden yazılır.

## Answer

**Kullanıcının onayını bekliyor.** Kullanıcı 27 Aralık 2026'da bilgisayar başından ayrılırken "planlanmış olan işleri bitir, durmadan devam et" dedi. Aşağıdakiler ajanın önerileridir; soru soru onaylanmadı.

**Sıra.** Her adım ayrı bir ticket'tır ve bütün testler geçerken biter:

1. **JSON biçimleri:** API kendi tiplerini alır, veritabanı biçimi testle sabitlenir. Gerisinden bağımsızdır.
2. **`domain` modelleri:** Dosyalar kavrama göre ayrılır, eksik modeller eklenir, tablo-model testi yazılır. SQL davranışı değişmez.
3. **Gönderim turu:** `Transact`, `SendChain`, son kontrol, tur sonucu ve yarım kalan batch. Örnek akış burada denendiği için ilk taşınan akıştır.
4. **Webhook ve kontrol yanıtı:** Sonuçlar, batch kararı ve provider kodlarının çevirisi.
5. **Hazırlama, iptal ve kapanış:** Son akışlar taşınır, eski yardımcılar silinir.
6. **Use case adları ve dosyaları:** Yalnızca ad ve yer değişir. En sona kalır, yoksa her adımın farkı ad değişikliğine karışır.

**Eski yardımcılar:** Eski ve yeni adımlar yalnızca 3. ve 5. adımlar arasında yan yana durur. Beşinci adımın kabul kriteri, eski yardımcıların silinmesidir.

**Ölçüm:** 3, 4 ve 5. adımlarda akışın transaction'ındaki sorgular taşımadan önce ve sonra sayılır, sayı artamaz. Süre üç dönüşümlü koşuda karşılaştırılır. Hazırlama akışı 5.000 kişiyle ölçülür. Sonuç ticket'a yazılır, ölçüm kodu depoda kalmaz.

**Testler:**

- **Birim testine geçenler:** Bekleme süresi ve hata serisi, sonraki iş anı, batch kararı, kampanyanın bitişi. Karar `domain`'de olduğu için veritabanı gerekmez.
- **Gerçek Postgres ile kalanlar:** Kilit, yarış, çökme, tekillik ve toplu SQL. Var olan süreç testi silinmez; yalnızca aynı kararın bütün durumlarını tekrar eden satırları birim testine iner.
