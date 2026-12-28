# AI arızalarının üretilmesi

Type: grilling
Status: resolved
Blocked by: 03

## Question

AI arızaları para harcamadan ve gerçek kod yolundan geçerek nasıl üretilir?

- Test modundaki `llm.Mock` gerçek istemciyi atlar; testler ise sahte Claude sunucusu kullanıyor (`backend/internal/test/testkit/claude.go`). Koşu hangisini kullanır?
- Hangi arızalar anlamlı: zaman aşımı, 429, 529, yarıda kesilen akış, bozuk çıktı, biten bütçe, yazarken ölen worker?
- Canlı modda koşu gerçek AI çağırır mı? Öneri: hiçbir koşu para harcamaz.
- D27'nin sözü nasıl gösterilir: AI en fazla bir kez daha çağrılır.

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

1. **Sahte AI koşu yöneticisinin içindedir** ve Claude'un akış biçimini konuşur. Koşunun kampanyası ona gerçek istemci koduyla (`llm.Live`) bağlanır; `llm.Mock` bu yolu atladığı için kullanılmaz. Hazır yanıtlar uygulamanın kodundadır.
   - **Elenen:** Mock provider'a koymak; uygulamanın kodunu paylaşamaz (D59). Ayrı container; fazladan servistir.
2. **Hiçbir koşu para harcamaz,** canlı modda da. Koşunun kendine ait sabit bir istek metni vardır. `worker` yalnızca bu metinden açılan kampanyanın çağrılarını sahte AI'a yollar, diğerleri değişmez: test modunda `llm.Mock`, canlı modda gerçek AI.
   - Sahte AI'ın ayrı istemcisi ve uydurma anahtarı vardır; gerçek anahtar ona gitmez. Adresini Compose verir.
   - Modelinin fiyatı sıfırdır, günlük bütçeden para ayrılmaz.
   - Metin örnek listesinde ve `GET /api/meta` yanıtında görünmez, ama test modunda kabul edilir. Kampanya listesinde koşunun kampanyasını ayırt ettirir. Kitlesi 3.000 SMS ve 5.000 email'lik hazır örneğinkiyle aynıdır.
   - **Bedeli:** Uygulama bu metni tanır. Bu bir yönlendirmedir, "ölmüş gibi yap" dalı değildir.
   - **Elenen:** Canlı modda koşuyu kapatmak; anahtar girmiş kişi modu hiç göremezdi.
3. **Arızalar ve sözleri:**

   | Arıza | Ne olur | Söz |
   |---|---|---|
   | Hata | Metin yazılırken iki çağrı 529 alır | Sistem bir kez kendisi dener, sonra hatayı gösterir; "Tekrar dene" ile tamamlanır |
   | Yanıt vermeme | İlk metin çağrısı susar | 105 saniyede hata görünür, çağrı kendiliğinden tekrarlanmaz; "Tekrar dene" ile tamamlanır |
   | Bozuk yanıt | İlk kural geçersiz gelir | Tek düzeltme çağrısıyla kendiliğinden düzelir |
   | Yazarken `worker` ölmesi | Metnin yarısında işi yapan `worker` öldürülür | Üretim en geç 3 dakikada yeniden başlar ve tamamlanır, AI en fazla bir kez daha çağrılır |

   Yarıda kesilen akış, "yanıt vermeme" ile aynı sözü denediği için; biten bütçe, sahte çağrı ücretsiz olduğu için eklenmez. İkisi de otomatik testlerde kalır.
4. **"Tekrar dene"yi yönetici yapar:** hatanın göründüğünü kaydeder, sonra normal API'yi çağırır. Olaylarda "tekrar denendi" yazar.
5. **AI koşusu gönderim yapmaz,** kampanya hazır olunca biter. Beş ortak söz yerine şu ikisi listelenir: "Kampanya hazır hale gelir" ve "Gereksiz ücretli çağrı yapılmaz".
6. **Çağrı sayısının tanığı sahte AI'dır.** Gelen her çağrı koşunun kaydına yazılır. Yalnızca yazmaya başlanan veya askıda kalan çağrı "ücretli" sayılır, 529 ile reddedilen sayılmaz. `worker` ölümünde metin için en fazla 2 ücretli çağrı olur. Ekran sayıyı ve gerçekte ücret ödenmediğini yazar. Çağrıların kaydı eksikse söz "denenmedi" olur.
7. **Zaman çizgisi:** "AI" satırı eklenir. AI arızası seçilince 0:00 kampanya oluşturmanın başlangıcıdır; SMS, Email ve Webhook satırları kapanır, nedeni yazar. AI arızası noktadır, süresi ayarlanmaz. `worker`, `api`, Valkey ve Postgres ölümüyle birleşebilir.

**Koddan okundu, denenmedi:** `llm.Live` sahte adrese testlerde `TestURL` ile bağlanıyor; aynı `worker` içinde iki istemcinin birlikte çalışması denenmedi. 3 dakikalık sınır da hesaptır, ilk koşularda ölçülür.
