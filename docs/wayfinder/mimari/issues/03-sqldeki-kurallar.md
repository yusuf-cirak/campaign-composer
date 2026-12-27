# SQL'de kalan ve domain'e taşınan kurallar

Type: grilling
Status: resolved
Blocked by: 02

## Question

SQL'e gömülü her iş kuralı için: karar Go'ya mı taşınır, yoksa SQL'de kalıp değeri mi `domain`'den alır?

- Kampanya sırası ve tekrarların payı, kanalın gönderim aralığı, duraklatmanın uzaması, ikinci kampanyada kapanan adres, kampanyanın bitişi, AI bütçesinin günlük limiti.
- AI bütçesi bugün tek SQL cümlesiyle ayrılır, bu yüzden iki çağrı limiti birlikte aşamaz. Karar `AIBudget`'a geçerse bu nasıl korunur?
- "Kim mesaj alır" kuralı bugün hem `isReached` SQL'inde hem `domain.CheckRecipients` içindedir. Binlerce satırı Go'ya taşımadan ikisinin ayrışması nasıl önlenir?
- Taşınan kural kilit altında kaç ek sorgu getirir?

## Answer

Kullanıcı 27 Aralık 2026'da kodu görerek onayladı. Yollar `backend/internal/` altındadır, satırlar `2ae1e4e` commit'ine göredir.

**Sınır:** Taşıma hiçbir akışa ek sorgu getirmez. Kullanıcı bunu istedi; sorgu sayısını artıran kural SQL'de kalır.

**`domain`'e taşınanlar** (sorgu sayısı aynı kalır):

| Kural | Bugün | Yeni yeri |
|---|---|---|
| Duraklatma eskisini kısaltmaz, hata serisi artar | `infrastructure/postgres/send.go:220`, `:233` | `SendChain`: satır kilitlenip okunur, değiştiyse yazılır |
| Zincirin sonraki iş anı | `infrastructure/postgres/send.go:292` | `SendChain`: aynı sorgu anları ayrı kolonlarda döndürür |
| Batch'in tümü aynı nedenle başarısız mı | `infrastructure/postgres/results.go:299` | `JudgeBatch`: SQL yalnızca durum ve nedene göre sayar |
| Kampanyanın bitişi | `infrastructure/postgres/settle.go:176` | `Campaign`: kanallarına `IsOpen` ile bakar, SQL'deki kopya silinir |

**SQL'de kalanlar** (sayılar ve durum adları `domain`'den gelir):

| Kural | Yeri | Neden |
|---|---|---|
| 10 turda bir tekrar önceliği | `infrastructure/postgres/send.go:34` | Seçim sorgusunun parçası; Go'da ek sorgu ister |
| 1,05 saniyelik aralık | `infrastructure/postgres/send.go:100` | Tek cümle; veritabanının saatine bağlı |
| Adresin kapanması ve açılması | `infrastructure/postgres/results.go:193` | Go'da tek hatalı kişi için sorgu 1'den 2'ye çıkar |
| AI bütçesinin limiti | `infrastructure/postgres/generations.go:115` | Limiti tek cümle korur |
| Süresi dolanlar, sahipsiz işler, iznin geri alınması | `results.go:334`, `prepare.go:131`, `consent.go:43` | Toplu seçim veya koşullu yazma |

- **Bedeli:** `AddressBlock` ve `AIBudget` durum ve değer taşır, son kararı SQL verir.
- **Kim mesaj alır:** `isReached` (SQL) ve `CheckRecipients` (Go) kalır. Gerçek Postgres'te izin, kapalı adres, "kapalıları da dene" ve kural uyumunun bütün birleşimlerini kuran bir test, sayımın, hazırlamanın ve son kontrolün aynı kişileri seçtiğini kanıtlar.
- **Saat:** Zaman karşılaştırmaları veritabanının saatini kullanır. `SELECT clock_timestamp() … FOR UPDATE` saati kilidi beklemeden önce hesaplayabilir; duraklatma yazılırken buna dikkat edilir.
- **Düzeltme (aynı gün):** Hata serisinin sıfırlanması SQL'de kalır (`send.go:222`). İlk sayım yanlıştı: seriden sonraki ilk sağlıklı turda okuyup yazmak 1 yerine 2 sorgu ederdi.
- **Denenmedi:** Sorgu sayıları koddan okundu. Deneme ticket'ında ölçülür.
