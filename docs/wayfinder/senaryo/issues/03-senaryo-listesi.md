# Senaryo listesi ve sözleri

Type: grilling
Status: resolved

## Question

Hangi arızalar ve hazır senaryolar olur, her biri neye söz verir?

- **Kaynaklar:** `DECISIONS.md` (özellikle D5, D19, D21, D22, D27, D43, D44, D55), biten ticket'ların kabul kriterleri, `backend/internal/test/` ve eski listenin "Takip" ve "Ortak" grupları.
- **Gruplar:** provider yanıtları, belirsiz sonuç, webhook, kişi sonuçları, worker ölümü, `api`, Valkey, Postgres ve mock provider kesintisi, AI, izin değişimi, iptal.
- **Ortak sözler:** Her koşuda denetlenenler nelerdir? "Kimse iki mesaj almaz" mutlak olamaz: D22, iki sorguda da bulunmayan mesajı bilerek yeniden gönderir.
- **Arızaya özel sözler:** Her birinin ölçülebilir hali ve süre sınırı. Örneğin worker ölümünde "kanal en geç 2 dakikada sürer".
- **Birleştirme:** Hangi arızalar çelişir ve birlikte seçilemez? Birleşince hangi söz değişir?
- **Bilinen sınırlar:** Mock provider ölünce bekleyen webhook'lar kaybolur (D59). Bu "geçti" mi sayılır, nasıl gösterilir?
- Hangi arıza bugün testle kanıtlı, hangisi hiç denenmemiş?

"River'da işin sahibi ve çökme sonrası kurtarma" araştırmasından gelenler:

- "Kanal en geç 2 dakikada sürer" sözü hatası birikmiş işte ve üst üste lider ölümünde tutmayabilir. Söz mü değişsin, ayarlar mı?
- Üç worker birden yokken süre öldürmeden değil, worker'ların dönüşünden mi sayılsın?
- D19'daki "1-1,5 dakika" ve "5 saniyede bir yedek" cümleleri hangi şartla doğru yazılır?

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

1. **Arızalar:**

   | Grup | Arızalar |
   |---|---|
   | Provider yanıtı | 429, 503, 500, 401, mesajı alıp yanıt vermeme, isteği çok geç işleme, bazı kişileri reddetme (400), kampanyayı reddetme (400), nedeni anlaşılmayan ret |
   | Provider kesintisi | Provider'a hiç ulaşılamaması |
   | Kişi sonucu | Telefon kapalı, sabit hat, STOP, spam şikâyeti, metnin herkeste reddi, tanınmayan hata |
   | Webhook | Geç, çift, sırasız, hiç gelmeyen |
   | Süreç ölümü | 1-3 worker, `api`, Valkey, Postgres |
   | AI | Hata, yanıt vermeme, bozuk yanıt, AI yazarken worker'ın ölmesi |
   | Kullanıcı | Gönderim sırasında iptal, gönderim sırasında izin kapanması |

   `web` ve Grafana ölmez: ilki gönderimi etkilemez, ikincisi koşunun izini siler.
2. **Ortak sözler:** Kimse kaybolmaz (herkes tek son duruma ulaşır, toplam hedefe eşittir). Kimseye aynı kanaldan iki mesaj teslim edilmez. Ekrandaki teslim sayısı provider'ın kaydıyla aynıdır. Son kontrolde izni kapalı olan kişiye mesaj gitmez. Kampanya kendiliğinden tamamlanır.
3. **Çift mesaj sözü kesindir.** Tek istisna "isteği çok geç işleme" arızasıdır (D22). Tanımı "Sözlerin denetlenmesi ve kanıt" ticket'ında sıkılaştı: gereksiz ikinci kabul, teslim edilmese de ✗ olur.
4. **Üçüncü işaret "bilinen sınır"dır.** Yalnızca önceden yazılmış sınır için, sayısıyla çıkar. Sınır aşılırsa sonuç ✗ olur.
5. **Worker ölümü:** Kanal, son worker ölümünden veya dönüşünden sonra en geç 2,5 dakikada sürer. D19'un süre cümlesi buna göre düzeltilir. Ölçülen en uzun süre 119,7 saniye, hesaplanan üst sınır yaklaşık 125 saniyedir.
6. **Provider kesintisinde** provider aldığı mesajları hatırlar; süreci ölmez, ona ulaşım kesilir. Kayıtları bellekte olduğu için ölseydi kanıt da silinirdi. Yöntemi "Provider arızalarının birleştirilmesi" ticket'ı seçer.
7. **500 kesintisi** ayrı ticket'tır: "Art arda gelen belirsiz yanıtta kanalın beklemesi".
8. **Arızaların kendi sözleri** (ortak sözlere ek):

   | Arıza | Söz |
   |---|---|
   | 429, 503, ulaşılamama | Kimse bu yüzden `failed` olmaz. 429'da kanal provider'ın istediği süre kadar bekler; diğerlerinde kesinti bitince en geç 100 saniyede sürer |
   | 401, anlaşılmayan ret | Kimse `failed` olmaz, kanal iptal edilmez. Ekran nedenini yazar, düzelince en geç 100 saniyede sürer |
   | 500 | Kimse bu yüzden `failed` olmaz ve iki mesaj almaz; kesinti bitince en geç 100 saniyede sürer ([karar](16-belirsiz-yanitta-bekleme.md)) |
   | Alıp yanıt vermeme | Mesaj provider'a sorularak bulunur, yeniden gönderilmez |
   | Çok geç işleme | Bilinen sınır: kişi en fazla 3 mesaj alır (ilk gönderim ve 2 tekrar) |
   | Bazı kişileri reddetme | Yalnızca o kişiler `failed` olur, kalanlara gönderilir |
   | Kampanyayı reddetme, metnin herkeste reddi | Yalnızca o kanal iptal olur, ekran nedenini yazar, diğer kanal sürer |
   | Telefon kapalı | En fazla 3 tekrar yapılır, aralıklarına uyulur, diğerleri beklemez |
   | Sabit hat | Tekrar yapılmaz, adres kapatılır |
   | STOP, spam şikâyeti | O kanalın izni kapanır, kişiye yeni mesaj gitmez |
   | Tanınmayan hata | Bütün batch'te görülürse kanal bir dakika bekler |
   | Webhook geç, çift, sırasız | Her sonuç bir kez sayılır |
   | Webhook hiç gelmiyor | Sonuç provider'a sorularak bulunur, yeniden gönderilmez |
   | Worker ölümü | 2,5 dakika sözü geçerlidir, yarım kalan batch kaybolmaz ve yinelenmez |
   | `api` ölümü | Gönderim hiç durmaz, kaçan webhook'ların sonucu sorularak bulunur, ekran kendisi yeniden bağlanır |
   | Valkey ölümü | Gönderim hiç durmaz |
   | Postgres ölümü | Dönüşünden sonra en geç 2,5 dakikada gönderim sürer |
   | AI arızaları | Hata ekranda görünür, tekrar denenebilir. Worker ölürse üretim en geç 3 dakikada yeniden başlar, AI en fazla bir kez daha çağrılır |
   | İptal | Yoldaki istek dışında yeni mesaj gitmez, bekleyenler `skipped` olur |
   | İzin kapanması | Son kontrolden önce kapanan izin mesajı durdurur |

   100 saniye, hesaplanan en kötü durum olan 88 saniyeye pay eklenmiş halidir ([karar](20-provider-90-saniye.md)).
9. **"Denenmedi" sonucu:** Arıza hiçbir şeye denk gelmediyse koşu ✓ yazmaz. Her arıza etkisinin kanıtını ister: 503 için provider'ın en az bir 503 döndürmesi, worker için yarım kalan bir iş.
10. **Birlikte seçilemeyenler:**
    - Aynı kanalda ve aynı anda "ulaşılamama" ile herhangi bir provider yanıtı.
    - Aynı kanalda, kanalı kapatan iki arıza (kampanyayı reddetme, metnin herkeste reddi, iptal).
    - Aynı kanalda "webhook hiç gelmiyor" ile diğer webhook arızaları.
    - AI arızaları ile gönderim arızaları. AI arızaları süreç ölümleriyle birleşebilir. AI koşusu gönderim yapmaz ve ortak sözlerin yerine kendi iki sözünü denetler ([AI arızalarının üretilmesi](12-ai-arizalari.md)).
    - Aynı kanalda, kabulü engelleyen bir arıza sürerken (429, 503, 500, 401, ulaşılamama, ret) 3. ve 4. ölüm anı, çünkü ikisi de provider'ın kabulünü bekler.
    - Postgres kapalıyken başlayan ve işi yapanı hedefleyen worker ölümü, çünkü işin sahibi Postgres'ten okunur. Üçünü birden öldürmek serbesttir.
11. **Birleşimde** her arızanın sözü geçerli kalır, süreler son arıza bitince başlar. "Hiç durmaz" sözleri yalnızca arıza tek başınayken geçerlidir. Kanalı kapatan bir arıza varsa o kanalda "gönderim sürer" sözü aranmaz.
12. **Hazır birleşimler** (altı hazır senaryo daha ["Hepsini çalıştır"ın kapsamı ve süresi](17-hepsini-calistir.md) ticket'ında):
    - Yarım iş, kayıt da yok: önce Valkey, sonra provider'ın yanıtı gelip Postgres'e yazılmadan worker ölür.
    - Kesintide ölen worker: SMS'te 503 sürerken, email gönderen worker ve bir worker daha ölür.
    - Sonuçları kaçıran `api`: `api` 5 dakika yokken webhook'lar gelir.
    - Her şey kapandı: Postgres ve 3 worker birlikte ölür.
    - Kararsız provider: 429, 503 ve 500 sırayla gelir.
    - Yarıda kalan iptal: iptal sürerken worker ölür.
    - Kötü gün: 429, çift ve sırasız webhook, 2 worker ve Valkey.
13. **Kampanya:** AI koşusu dışındaki her koşu 3.000 SMS ve 5.000 email gönderir; istek metni koşulara aittir ([AI arızalarının üretilmesi](12-ai-arizalari.md)). Sabit hat, STOP ve spam koşu başına 10 kişiyle sınırlıdır, çünkü kapanan adres ve izin geri açılmaz.
14. **Bitiş:** Koşu, kampanya tamamlanınca değil, bütün mesajların sonucu gelince biter; email kanalı sonuçları beklemeden `completed` olur (D44). Süre sınırı aşılırsa eksik sözler ✗ olur.
