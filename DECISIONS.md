# Smart Campaign Composer: Kararlar

Her madde kararı, nedenini ve elenen seçenekleri içerir.

**Hedef:** Uygulamaya hazır bir spec ve sıralı iş listesi. Kodlama ayrı oturumlarda yapılır.

**Öncelik:** Sistemin yalnızca çalışması değil, güvenli ve güvenilir olması. Gereksiz retry ve gereksiz AI çağrısı maliyettir.

Terimler [GLOSSARY.md](GLOSSARY.md) dosyasındadır.

## Kitle

### D1. Davranışlar key-value satırları olarak tutulur
**Karar:** `customer_behaviors(event_id, customer_id, behavior_type, behavior_key, value_text, value_numeric, occurred_at)`. Bir olayın her özelliği ayrı satırdır; `event_id` aynı olayın satırlarını birleştirir.

**Neden:** Müşterinin analitik verisi sınırsız çeşittedir, sabit kolonlar yetmez. AI hangi özelliği sorgulayacağını önceden bilmediğimiz kurallar üretir; bu yapıda yeni bir özellik, yeni index gerektirmeden hızlı sorgulanır. Değerlerin metin ve sayı olarak ayrılması `"900" > "1200"` gibi metin karşılaştırması hatalarını önler.

**Elenen seçenekler:**
- `category` ve `amount` gibi sabit kolonlar: yeni veri tiplerini taşıyamaz.
- Olay başına JSONB: diskte daha küçüktür ve aynı olayın birden çok özelliğini daha hızlı filtreler. Ancak tek özellik filtresinde yavaş kaldı ve en hızlı hali her alana ayrı index gerektirir.
- "Son 30 günde 3 kez" gibi hazır özet değerler: her gün eskir ve farklı bir zaman aralığını yanıtlayamaz.

**Ölçüm:** Postgres 17, sentetik veri, tek bağlantı, veri cache'te.

| 3 milyon olay | JSONB, genel index | JSONB, alana özel index | Key-value |
|---|---|---|---|
| Tek özellik filtresi | 28 ms | 5 ms | 1,4 ms |
| Aynı olayda iki özellik | 29 ms | 4 ms | 18 ms |

| 1 milyon olay, olay başına 3 özellik | JSONB | Key-value |
|---|---|---|
| Tablo | 126 MB | 209 MB |
| Index'ler | 89 MB | 270 MB |
| Toplam | 215 MB | 479 MB |

Olay başına tek özellik olduğunda key-value tablosu daha küçüktür (74 MB'a karşı 84 MB). Bu projenin veri boyutunda disk farkı önemsizdir.

### D2. AI SQL üretmez, JSON kuralı üretir
**Karar:** İzinli davranış tipleri, özellikler ve operatörler Go kodunda tek katalogdur. Prompt, doğrulama ve seed bu katalogu kullanır. Backend kuralı doğrular ve parametreli SQL'i kendisi kurar.

**Neden:** LLM çıktısı güvenilmeyen girdidir. Tek katalog, AI'a söylenen ile backend'in kabul ettiğinin ayrışmasını önler.

**Elenen seçenek:** Ayrı bir `event_definitions` tablosu. Aynı bilgi için ikinci bir yer oluştururdu.

### D3. Kitle sayısı başlatmadan önce gösterilir
**Karar:** Sayı, segment kuralı ve kanal izni birlikte uygulanarak hesaplanır. Sayı 0 ise kampanya başlatılamaz.

**Neden:** Pazarlamacı yanlış veya boş bir kitleyi para harcanmadan ve mesaj gitmeden görür.

### D4. Desteklenmeyen koşullar gösterilir ve onaylatılır
**Karar:** AI uygulayamadığı koşulları yanıtında listeler. Pazarlamacı onaylamadan içerik üretilmez ve kampanya başlatılamaz.

**Neden:** Kişi sayısı bu hatayı her zaman yakalamaz. "İstanbul'daki kedisi olanlar" isteğinde kedi koşulu atılırsa sayı 0 değil, tüm İstanbul olur. İçeriğin beklemesi, pazarlamacı vazgeçerse ikinci AI çağrısının parasını kurtarır.

### D5. İzin ve kural her denemeden hemen önce yeniden kontrol edilir
**Karar:** Retry'lar dahildir. Uymayan gönderim hata değil, `skipped` olur.

**Neden:** İzinler sürekli değişir; sistemde bunları rastgele değiştiren bir worker vardır. Ayrıca onaydan sonra alışverişini yapan kişiye sepet hatırlatması gitmemelidir.

**Bilinen sınır:** İstek provider'a çıktıktan sonra gelen izin iptali o mesajı durduramaz.

## İçerik

### D6. AI kampanya başına çalışır, kullanıcı başına çalışmaz
**Karar:** Her kanal için tek template üretilir. Kişiselleştirmeyi backend yapar.

**Neden:** AI maliyeti kitle büyüklüğünden bağımsız kalır, AI kişisel veri görmez ve pazarlamacı giden metni onaylayabilir.

**Elenen seçenekler:** Kullanıcı başına çağrı pahalıdır ve onaylanamaz. Kullanıcı grubu başına template sonradan eklenebilir.

### D7. SMS metninde ve email konusunda kişiye özel değişken yoktur
**Karar:** `{{first_name}}` gibi değişkenler yalnızca email gövdesinde desteklenir. SMS en fazla 160, email konusu en fazla 80 karakterdir. Aşılırsa kampanya başlatılamaz. Limit AI'a kural olarak verilir, bağlayıcı kontrolü backend yapar.

**Neden:** Ad ve soyad bu alanlarda gerekli değildir. Çıkarılınca uzunluk herkes için aynı olur ve onay anında kesin bilinir. Uzun konu mobil cihazda kesilebilir, bu yüzden uyarmak yerine engellenir.

**Elenen seçenek:** Değişkene izin verip kitledeki en uzun isimle kontrol etmek. Gereksiz karmaşıktır.

**Not:** Türkçe karakterler SMS'i 70 karakterlik parçalara bölebilir. Case sınırı 160 karakter olduğu için bu yalnızca maliyet uyarısıdır.

### D36. Her mesaja sabit bir ret metni eklenir
**Karar:** Email'in altına çıkış bağlantısı, SMS'in sonuna " RET yaz 1234" eklenir. Metni AI değil backend ekler. SMS'in 160 karakter sınırına bu metin dahildir; pazarlamacıya ve AI'a 147 karakter kalır.

**Neden:** Türkiye'de ticari mesajda alıcıya ret imkânı sunulması gerekir. AI'a bırakılırsa metin unutulabilir veya değişebilir.

**Bilinen sınır:** Yalnızca metin eklenir; çıkış sayfası ve gelen SMS işleme yoktur.

### D8. Pazarlamacı çıktıyı ekranda düzeltir
**Karar:** Metin elle düzenlenir veya AI'a talimat yazılır. Kitle, SMS ve email kartlarının ayrı talimat kutusu vardır. Bütün sonuçlar aynı backend doğrulamasından geçer. Stream edilen metin doğrulanana kadar taslaktır ve onaylanamaz.

**Neden:** Son sözü pazarlamacı söyler. Ayrı kutular yalnızca ilgili kısmın AI'a gitmesini sağlar; kitle değişince metinler korunur.

## AI

### D37. Test modu ve canlı mod
**Karar:** `.env` dosyasında `AI_API_KEY` varsa canlı mod, yoksa test modu çalışır. Arayüz modu sürekli gösterir. Test modunda mock LLM yalnızca hazır örnek istekleri yanıtlar; başka istekte bunu açıklar ve örnekleri gösterir. İki modda da mesajlar yalnızca mock provider'a gider.

**Neden:** Uygulama key olmadan da denenebilmelidir. Mock LLM'in rastgele kural üretmesi gerçek AI hatası sanılabilir.

### D9. AI iki adımda çalışır
**Karar:** Önce kural (geçerli kampanya mı, segment, kanallar, desteklenmeyen koşullar), sonra içerik. Kanalları prompt belirler. Arada backend doğrular ve sayar.

**Neden:** İstek geçersizse veya kitle 0 ise ikinci çağrıya para harcanmaz.

### D10. Hatalı içerik otomatik olarak AI'a geri gönderilmez
**Karar:** Hata ekranda gösterilir. Prompt'ta SMS hedefi 130 karakter verilir. Tek istisna geçersiz segment kuralıdır; bir otomatik deneme yapılır.

**Neden:** Otomatik deneme para yakar ve metni pazarlamacı zaten düzeltebilir. Bozuk JSON kuralını ise düzeltemez.

### D11. Gereksiz AI çağrısı yapılmaz
**Karar:** Elle düzenleme AI'a gitmez. Sayfa yenilenince kayıtlı sonuç gösterilir. Çift tıklama tek çağrıdır. Yeniden üretim yalnızca seçilen kanalı üretir.

**Neden:** Her fazladan çağrı doğrudan maliyettir.

### D12. Prompt injection'a karşı katmanlı savunma
**Karar:** Backend uzunluk ve biçimi kontrol eder, ilk AI çağrısı kampanya dışı istekleri reddeder. AI'ın veritabanına, araçlara ve kişisel veriye erişimi yoktur. Çıktı yalnızca izinli alanları ve izinli domain'leri içerebilir. Gönderim insan onayı ister.

**Neden:** Prompt kontrolü atlatılabilir. Atlatıldığında da saldırganın yapabileceği bir şey kalmamalıdır.

**Elenen seçenek:** Ayrı bir "prompt güvenli mi" AI çağrısı. Ek maliyettir ve o da kandırılabilir.

### D29. Model ayardan seçilir, günlük harcama tavanı vardır
**Karar:** Varsayılan model Claude Opus 5.6, günlük tavan 5 dolardır. Eval Sonnet ve Haiku ile de çalıştırılır; eşikleri geçen modeller arasından seçim yapılır. Tavanı uygulama kendisi hesaplar.

**Neden:** Doğruluk eval ile ölçülmeden ucuz modele geçmek tahmindir. Tavan, limitler aşılsa bile maliyeti sınırlar.

### D35. Bütün LLM'ler Bifrost üzerinden tek formatta çağrılır
**Karar:** Bifrost Go kütüphanesi olarak süreç içinde çalışır ve kendi küçük interface'imizin arkasında durur. Bifrost'un retry'ı kapatılır, retry'ı biz yazarız. Testler aynı interface'in mock halini kullanır.

**Neden:** Provider değişince iş kodu değişmemelidir. Retry tek katmanda olmazsa denemeler çarpılır ve AI maliyeti artar. Bifrost, Claude'un yerleşik JSON şemasını kullanır, ek servis istemez ve Go seçenekleri arasında çok daha yaygındır (24 Aralık 2026'da 10.655 GitHub yıldızı, any-llm-go 163).

**Elenen seçenekler:**
- LiteLLM: en yaygın olanıdır (65.747 yıldız) ama ayrı bir Python servisidir. Bifrost denemesi başarısız olursa yedek plandır.
- any-llm-go: çok daha az kullanılır ve altındaki SDK'nın retry'ını kapatan bir ayar bulunamadı.
- Resmi Anthropic SDK: yalnızca Claude'u destekler.

### D30. Email gövdesini AI yapılandırılmış alanlar olarak üretir
**Karar:** AI başlık, paragraflar ve buton metni üretir. HTML'i sabit şablonumuz oluşturur. Kişisel değerler HTML'e yazılırken escape edilir.

**Neden:** Ham HTML, ekranda script çalıştırılmasına (XSS) yol açabilir.

## Gönderim

### D13. Kişi, izin verdiği her seçili kanaldan bir mesaj alır
**Karar:** `deliveries` üzerindeki unique key: `campaign_id + customer_id + channel`.

**Neden:** "Aynı mesaj iki kez gitmez" kuralını uygulama kodu değil, veritabanı garanti eder.

### D14. SMS ve email ayrı yönetilir
**Karar:** Her kanalın sırası, limiti, `Retry-After` beklemesi ve circuit breaker'ı ayrıdır.

**Neden:** Bir kanaldaki sorun diğerini durdurmamalıdır. İki kanalı da sunan provider'larda bile limitler ve hatalar farklıdır.

### D15. Arka plan işleri River ile Postgres'te çalışır
**Karar:** Kampanya durumu ve "alıcıları hazırla" işi aynı transaction'da yazılır. İşleri [River](https://github.com/riverqueue/river) yürütür. Hangfire gibi, uygulamanın kendi veritabanını kullanan açık kaynaklı bir Go kütüphanesidir. Şu işler River'dadır: alıcı hazırlama, gönderim zinciri (D19), modüller arası durum olayları, temizlik ve izin değiştirici.

**Neden:** İş ile durum [birlikte kaydedilir veya birlikte iptal olur](https://riverqueue.com/docs/transactional-enqueueing). Başlatılan kampanya kaybolmaz. Kendi kuyruğumuzu, outbox tablomuzu ve zamanlayıcımızı yazmayız.

**Kurallar:**
- River bir işi [birden çok kez çalıştırabilir](https://riverqueue.com/docs/reliable-workers). Bütün işler tekrar çalışmaya dayanıklı yazılır.
- River yarıda kalan **işi** tekrar başlatır. Hangi **mesajın** tekrar gönderileceğine D21 ve D22'ye göre bizim kodumuz karar verir. AI çağrıları River'da çalışmaz, çünkü otomatik tekrar para yakar.
- River çöken bir işi varsayılan olarak [1 saat sonra](https://riverqueue.com/docs/maintenance-services) kurtarır. Bizde gönderim işinin zaman aşımı 30 saniye, kurtarma süresi 60 saniyedir. Alıcı hazırlama işinin zaman aşımı 5 dakikadır.

**Elenen seçenekler:**
- Kendi outbox'ımız: River'ın hazır verdiğini yeniden yazmak olurdu.
- asynq: Redis ister ve iş, kampanya durumuyla aynı transaction'da yazılamaz.

**Bilinen sınır:** River henüz 1.0 değildir (v0.51.3, 18 Aralık 2026). Sürüm sabitlenir. Karar dokümana dayanır, deneme yapılmadı.

### D16. Kişi kaydı `deliveries` tablosudur, NATS kullanılmaz
**Karar:** Her kişi ve kanal için `deliveries` tablosunda bir satır vardır. Bu tablo kime ne olduğunun kaydıdır; işi worker'lara River dağıtır. NATS projeden çıkarıldı.

**NATS neden çıkarıldı:**
- Yalnızca üç haber taşıyordu: kampanya başladı, durum değişti, sayılar değişti. Kişiler zaten `deliveries` tablosundaydı.
- Postgres'e yazıp sonra NATS'a yollamak arada çökmeye açıktır. Bunu önlemek için outbox yine gerekirdi.
- Olayları tek bir uygulama dinliyor. Bir servis, iletici kodu ve "NATS kapalı" senaryosu karşılığında kazanç yoktu.

**Neden her kişi ayrı bir River işi değil:** 5.000 mesaj 5.000 iş yerine yaklaşık 50 iş olur. Limit 100 mesajda bir sorguyla korunur ve provider'ın toplu gönderimi kullanılır.

**Elenen seçenekler:**
- NATS'ta kanal başına kuyruk: tekrar teslim ve gecikmeli deneme hazır gelirdi. Ama mesaj sayısına göre hız limiti bulunamadı (D20), izin ve tekillik için Postgres'e yine gidilirdi ve iki kuyruğu eşit tutmak ek iş olurdu.
- `deliveries` tablosunu kaldırıp kişi kaydını River işinde tutmak: mümkündür, çünkü biten işlerin [saklama süresi ayarlanabilir](https://riverqueue.com/docs/maintenance-services). Ama her kişi yine ayrı iş olur ve toplu gönderim ile eşit pay kaybedilir.
- Kendi kuyruğumuzu `deliveries` üzerinde yazmak: sahiplenme, süre takibi ve çökeni kurtarma kodunu biz yazardık. Bunları River hazır verir.

**Yeniden değerlendirilir:** Olayları başka bağımsız servisler de dinlemeye başlarsa veya hacim Postgres'i zorlarsa.

### D39. Temporal kullanılmaz
**Karar:** Gönderim akışı Temporal ile değil, River ve `deliveries` tablosuyla yürür.

**Neden:** Akışta az adım vardır. Temporal çökme sonrası devamı ve adım geçmişini hazır verir, ama işin zor kısımları yine bizde kalır:
- [Hız limiti](https://docs.temporal.io/develop/worker-tuning-reference) mesajı değil, başlatılan görevi sayar.
- Worker gönderip bildirmeden çökerse [görev tekrar çalışır](https://docs.temporal.io/activity-definition). `message_id` ve sorgu yine gerekir.
- Tamamlanan adımın sonucu saklanır. İzin kontrolü ayrı adım olursa, gönderme tekrarlanırken eski "evet" geçerli kalır ve izinsiz mesaj gider. Kontrol ile gönderme aynı adımda olmalıdır; River'da da aynısı yapılır.
- İşi kampanya durumuyla aynı transaction'da başlatma, izin kontrolü, tekillik ve sayaçlar yine bizde kalır.

**Bedeli olurdu:** Ek sunucu ve veritabanları, [workflow başına 51.200 olay sınırı](https://docs.temporal.io/self-hosted-guide/defaults), workflow kodunda sürümleme ve ikinci bir retry katmanı.

**Yeniden değerlendirilir:** Zamanlanmış gönderim, durdurup sürdürme veya çok adımlı müşteri akışları kapsama girerse. Karar dokümana dayanır, deneme yapılmadı.

### D17. Kişi bazlı kayıt tutulur, ekran sayaçlardan beslenir
**Karar:** `deliveries` kişi durumunu, `campaign_stats` kanal, sonuç ve neden bazında sayıları tutar. İkisi aynı transaction'da güncellenir. `deliveries` satırları kampanya bittikten 7 gün sonra silinir.

**Neden:** Pazarlamacı tek tek kişileri değil toplamları görmek ister. Ancak worker yarıda çökerse sayaç kime gönderildiğini söyleyemez. Saniyede 100 limiti nedeniyle kişi bazlı kayıt Postgres için düşük bir yüktür.

**Elenen seçenekler:**
- Yalnızca batch aralıkları ve sayaçlar: yarım kalan batch'te çift gönderime yol açar.
- Cache'te günlük: sayaçla aynı transaction'da yazılamaz ve silinirse bilgi kaybolur. Bu yüzden Redis yoktur.
- Ekran bildirimini River işiyle yollamak: işi `worker` çalıştırır, tarayıcının açık bağlantısı ise `api` sürecindedir. Sayaçları `api` okur (D26).

### D18. Kişileri hazırlama işi tekrar çalışabilir
**Karar:** Kurala uyanlar `deliveries` tablosuna yazılır, var olanlar atlanır, bitince `expanded_at` yazılır.

**Neden:** "Bu kampanyanın bir kaydı varsa iş yapılmıştır" kontrolü, yazma yarıda kesilirse kalan kişileri sessizce kaybeder.

### D19. Kanal başına tek gönderim zinciri vardır
**Karar:** Her kanalda aynı anda tek bir River işi çalışır. İş 100 kişi alır, sırasını bekler, izinleri kontrol eder, tek istekle gönderir. Sonuçları, kampanya sayaçlarını ve sonraki işi aynı transaction'da yazar. Böylece kanalın gönderim sonuçlarını aynı anda tek bir iş yazar (single writer). 100 kişi, bekleyeni olan kampanyalardan eşit pay alınarak seçilir.

**Neden:**
- Worker'lar aynı satır için yarışmaz, kendi sahiplenme kodumuz gerekmez.
- Bir milyon kişilik kampanya, 50 kişilik kampanyayı saatlerce bekletmez.
- Farklı kampanyaların kişileri aynı istekte gider, sıra boşa harcanmaz.
- Sonuç ile sayaç ayrışamaz.
- Veritabanına batch başına iki toplu yazma yapılır: göndermeden önce `sending`, gönderdikten sonra sonuç.

**Elenen seçenekler:**
- Kampanya başına zincir: 10 kişilik 10 kampanya 10 sıra harcar.
- Hiç kapanmayan döngü: zaman aşımına takılır ve worker'ın düzgün kapanmasını zorlaştırır.
- Sayaçları ayrı River işiyle artırmak: iş iki kez çalışırsa sayaç iki kez artar.
- Sırayı kampanyaya göre değil geliş zamanına göre vermek: bir milyon kişilik kampanya kanalı yaklaşık 3 saat tutar.
- Birkaç batch'in sonucunu bellekte biriktirip yazmak: 10 batch biriktirip çökülürse 100 yerine 1.000 kişi "belki gitti" durumuna düşer. Azalttığı yük zaten küçüktür. `sending` yazımı da ertelenemez, yoksa çökmeden sonra mesajın gitmiş olabileceği bilinemez.

**Ölçüm:** Postgres 17, 1 milyon satır, tek bağlantı, 10-15 saniyelik tek çalıştırma, başka yük yok. Süreye `sending`, sonuç ve sayaç yazımı dahildir; eşit paylı seçim ve izin sorgusu dahil değildir.

| Yazma | Süre | Kapasite |
|---|---|---|
| 100 kişi birlikte | 100 mesaj için 6,9 ms | yaklaşık 14.500 mesaj/sn |
| Tek tek | 1 mesaj için 5,4 ms | yaklaşık 186 mesaj/sn |

Limit nedeniyle kanal başına saniyede yaklaşık bir batch yazılır. İki kanal birlikte saniyede yaklaşık 14 ms yazma eder.

**Zincir koparsa:** 5 saniyede bir çalışan periyodik iş, bekleyen kişi varsa zinciri yeniden başlatır.

**Bilinen sınırlar:**
- Aynı kanalda paralel gönderim yoktur. Provider yaklaşık 1 saniyeden yavaşsa hız düşer; 3 saniyede yaklaşık 33 mesaj/sn (hesap).
- Worker çökerse o kanal, iş kurtarılana kadar yaklaşık 1 dakika durur.

### D20. Kanal başına saniyede en fazla 100 mesaj, worker sayısından bağımsızdır
**Karar:** Bütün worker'lar her kanal için veritabanındaki tek satırdan sıra alır. Sıralar 1,05 saniye aralıklıdır ve bir sırada en fazla 100 mesaj gider. Sırasına 50 ms'den fazla geç kalan worker göndermez, yeni sıra alır. Aktif kampanyalar 100 kişilik payı eşit bölüşür.

**Neden:** Worker sayısını artırmak limiti değiştirmemelidir. Limit, alma (claim) anında değil gönderme anında uygulanır, çünkü provider gönderme hızını ölçer. 1 milyon kişilik kampanya kanalı yaklaşık 3 saat doldurur; küçük kampanya bunu beklememelidir.

**Elenen seçenekler:**
- Limiti Redis'te tutmak: aynı algoritma gerekir. Kanal başına saniyede yaklaşık 1 sorgu olduğu için Redis'in hızı fayda sağlamaz. Ek bir servis ve hata noktasıdır; kalıcı kayıt açılmazsa yeniden başlayınca sıra bilgisi silinir.
- Claim anında saymak: worker aldığı mesajları geç gönderirse iki batch aynı saniyeye denk gelir.
- Her işin kendi zamanlayıcısını bellekte tutması: iki iş aynı kanala gönderirse saniyede 200 mesaj çıkar.
- NATS'ın ayarları: [`RateLimit`](https://pkg.go.dev/github.com/nats-io/nats.go/jetstream) saniyedeki biti, [`MaxAckPending`](https://docs.nats.io/learn/jetstream/worker-pool) aynı anda işlenen mesajı sınırlar. İkisi de saniyedeki mesaj sayısı değildir.
- River'ın ayarları: `MaxWorkers` aynı anda çalışan işi sınırlar. Dokümanında saniyelik limit bulunamadı.
- Temporal'ın kuyruk limiti: işin worker'a verildiği anı sınırlar, mesajın gönderildiği anı değil (D39).

Limit küçük bir interface'in arkasındadır; trafik çok artarsa yalnızca bu parça Redis'e taşınır.

**Ölçüm:** Postgres 17, 10 eşzamanlı worker, 0-800 ms rastgele gecikme, yaklaşık 33 saniyelik tek çalıştırma.

| Tasarım | Herhangi bir 1 saniyede en fazla |
|---|---|
| Geç kalma kontrolü yok | 200 mesaj |
| Geç kalan sırasını bırakır | 100 mesaj |

**Bilinen sınır:** Ağ gecikmesindeki oynama provider'a varış aralığını değiştirebilir. Provider bu durumda 429 döner ve D21 uygulanır.

### D21. Hatalar sınıflarına göre ele alınır

| Durum | Davranış | Neden |
|---|---|---|
| Bağlantı kurulamadı, 503, geçici alıcı hatası | Artan bekleme ve jitter ile en fazla 5 deneme | Mesajın gitmediği biliniyor, sorun geçici |
| 429 | Kanala `paused_until` yazılır, sonraki iş o ana açılır, deneme hakkı yanmaz | Sorun kişide değil kanalda; beklerken worker meşgul edilmez |
| Belirsiz: timeout, 504, çökme | D22 | Gidip gitmediği bilinmiyor |
| Geçersiz numara, hard bounce | Tekrar yok, `failed` | Tekrar sonucu değiştirmez |
| STOP, spam şikâyeti | `skipped`, o kanalın izni kapatılır | Alıcı mesaj istemiyor |
| 401, 403 | Kanal durur, alarm verir | Hata bizde; alıcılar `failed` olmamalı |
| Batch'in bir kısmı hatalı | Yalnızca hatalı kişiler tekrar sıraya girer | Başarılı olanlara ikinci mesaj gitmez |
| Tüm batch 400 | Batch ikiye bölünüp tekrar denenir | Tek bozuk kayıt diğerlerini engellemez |
| Art arda hatalar | Circuit breaker kanalı duraklatır | Kapalı provider'a boşuna istek gitmez |

`Retry-After` saniye ve HTTP tarihi formatlarında okunur.

**Değerlendirilip eklenmeyenler ve sonuçları:**
- Provider kesintisini deneme hakkı yakmadan beklemek: eklenmedi. Uzun kesintide kişiler 5 denemeyi tüketip `failed` olabilir.
- Mesaja 24 saatlik son kullanma süresi: eklenmedi. Kanal uzun süre duraklarsa mesaj geç gidebilir.
- Art arda gelen 400 yanıtlarında kanalı durdurmak: eklenmedi. Bozuk istek üretirsek birçok kişi `failed` olabilir.

### D22. Belirsiz sonuç önce provider'a sorulur, bulunamazsa tekrar gönderilir
**Karar:** Sıra şöyledir: önce kendi kaydımıza bakılır, `sent` ise iş biter. `sending` kaldıysa provider'a sorulur. Ancak orada da yoksa yeniden gönderilir. Her mesajın kendi `message_id` değeri vardır. Provider'a bu ID ile iki kez sorulur; bulunamazsa aynı ID ile en fazla 2 kez tekrar gönderilir. Mock provider'da sorgu ve tekilleştirme ayrı ayrı kapatılabilir, varsayılan açıktır.

**Neden:** Nadir durumda çift mesaj, hiç gitmeyen mesajdan iyidir. Sorgu, çift gönderim ihtimalini azaltır. Anahtar batch'e değil kişiye aittir, çünkü çökme sonrası batch'in üyeleri değişir.

**Elenen seçenek:** Tekrar göndermemek için cache. İlk kontrolü `deliveries` zaten yapar.
- Provider mesajı alıp worker sonucu yazamadan ölürse sonuç cache'e de yazılmamıştır. Cevabı yalnızca provider bilir.
- Cache silinirse gitmiş mesaj "gitmedi" görünür.
- Hız kazandırmaz, çünkü kontrol 100 mesajda bir sorgudur.

**Bilinen sınır:** Sorgu ve tekilleştirme desteği olmayan provider'da çift gönderim tamamen önlenemez.

## Güvenlik

### D23. Login yoktur, anonim kimlik vardır
**Karar:** Sunucu kimliği üretir ve imzalı, `HttpOnly` cookie olarak verir. Kampanyayı yalnızca oluşturan kimlik görür. İstek limiti kimliğe ve IP'ye göredir. Tüm sistem için günlük AI harcama tavanı vardır.

**Neden:** Case login istemiyor. Tarayıcının ürettiği ID değiştirilebilir. Cookie de silinebildiği için asıl maliyet koruması IP limiti ve harcama tavanıdır.

## Teslim

### D24. Teslim edilecekler
`docker compose up` (seed ve mock provider dahil), `make test`, `README.md`, `DECISIONS.md`, `ai-sessions/`.

### D25. Seed 10.000 müşteri ve hazır kitleler içerir
**Karar:** Sabit rastgelelik anahtarıyla her kurulumda aynı müşteriler oluşur. Tarihler kurulum anına göre hesaplanır. Davranış verisi, katalogdaki değerleri kullanan örnek prompt'ların şu büyüklükte kitleler seçeceği şekilde üretilir:

| Örnek prompt'un seçtiği | Mesaj |
|---|---|
| Case'teki İstanbul örneği, SMS ve email | yaklaşık 1.000 |
| SMS isteyen kampanya | 3.000 |
| Email isteyen kampanya | 5.000 |
| İki kanalı isteyen kampanya | 3.000 SMS ve 5.000 email |
| Kimsenin uymadığı kural | 0 |
| Desteklenmeyen koşul ve prompt injection | uyarı veya ret |

Kanalı seed değil prompt belirler. İzinleri rastgele değiştiren worker değişikliği 2 dakika sonra geri alır ve ayarla kapatılabilir.

**Neden:** Rate limit, retry ve canlı takip ancak binlerce mesajlık gönderimlerde gözlemlenebilir. Sabit tarihler "son 30 gün" kurallarını zamanla boşa düşürür. İzin worker'ı açıkken kesin sayı bekleyen testler çalışamaz. Değişiklikler geri alınmazsa izin oranı saatler içinde %50'ye kayar ve hazır kitleler bozulur.

## Canlı takip

### D26. Ekrana akış SSE ile yapılır
**Karar:** AI metni ve gönderim durumu SSE ile gider. Başlatma ve talimatlar normal HTTP isteğidir. Ekran yeniden bağlanınca güncel durumu veritabanından alır. İzlenen kampanyanın sayılarını `api` saniyede bir veritabanından okur.

**Neden:** Akış yalnızca sunucudan ekranadır. SSE, Fiber v3 içinde yerleşiktir ve tarayıcı kopunca kendisi yeniden bağlanır.

**Elenen seçenek:** WebSocket. Çift yönlü iletişime ihtiyaç yoktur; ayrı paket ister ve yeniden bağlanmayı bizim yazmamız gerekir.

**Bilinen sınır:** HTTP/2 yoksa tarayıcı, domain başına tüm sekmelerde toplam 6 bağlantı açar.

### D27. AI üretimi tarayıcı bağlantısına bağlı değildir
**Karar:** Sekme kapansa bile üretim tamamlanır ve kaydedilir.

**Neden:** Aynı metin için ikinci kez para harcanmaz.

## Test

### D28. Testler mock LLM, eval gerçek Claude kullanır
**Karar:** `make test` API key istemez. `make eval` yaklaşık 40 Türkçe örneği gerçek Claude'a yollar. Kural örneklerinde seçilen müşteriler karşılaştırılır. İçerikte limit, indirim oranı ve yasak değişken; ayrıca prompt injection örnekleri kontrol edilir. Eşikler: güvenlik %100, kural doğruluğu en az %90.

**Neden:** Testler ücretsiz ve tekrarlanabilir olmalıdır. Aynı kitle farklı JSON'larla yazılabildiği için metin karşılaştırması yanlış hata verirdi.

**Test ortamı:** `make test` gerçek Postgres'i geçici container'da açar. Testler bitince container, ağ ve volume'lar silinir; test süreci çökse bile temizlik ayrı bir yardımcı container (Ryuk) tarafından yapılır.

**Kanıtlanacak durumlar:**
- Worker gönderim ortasında ölünce kimse kaybolmaz; mock'un tekilleştirmesi açıkken kimse iki mesaj almaz.
- 5 worker birlikte çalışırken kanal saniyede 100 mesajı aşmaz.
- `Retry-After` iki formatta da uygulanır.
- İzni gönderimden önce kapanan kişiye mesaj gitmez.
- Hazırlama işi iki kez çalışınca kampanya iki kez başlamaz.

**Neden gerçek servisler:** Bu hataların çoğu sahte veritabanında görünmez.

## Platform

### D31. Servisler
**Karar:** `web`, `api`, `worker`, `mock-provider`, `postgres`, `otel-lgtm`. `api` ve `worker` aynı Go kodundan iki ayrı süreçtir.

**Neden:** AI trafiği gönderimi yavaşlatmaz ve worker sayısı ayrı artırılabilir.

### D38. Kod modular monolith olarak düzenlenir
**Karar:** Dört modül vardır: `audience`, `composer`, `campaign`, `delivery`. Her modülün kendi Postgres şeması ve migration'ları vardır. Modüller birbirini yalnızca `contracts` paketinden ve River işi olarak taşınan olaylardan tanır. Gizli kod Go'nun `internal/` kuralıyla, import yönü ayrıca testle korunur.

**Neden:** Kod büyüdükçe parçalar bağımsız değiştirilebilmeli ve test edilebilmelidir. Sınırı derleyici korursa gözden kaçmaz. Bir modülü sonradan ayrı servise çıkarmak yeniden yazmak gerektirmez.

**Elenen seçenekler:**
- Mikroservisler: ağ hataları ve dağıtık işlemler getirir, bu ölçekte faydası yoktur.
- Modülsüz tek proje: tablolar ve kurallar zamanla birbirine bağlanır.
- Her modüle ayrı çalıştırılabilir host: ayırma ihtiyacı doğana kadar gereksizdir. `api` ve `worker` bütün modülleri birleştirir.

**Bedeli:** `delivery` müşteri tablosuna doğrudan bakamaz. Alıcıları `audience` üzerinden sayfa sayfa alır; tek bir `INSERT ... SELECT` kadar hızlı değildir.

### D32. Migration ve seed Go kodundan, servis açılırken çalışır
**Karar:** Migration dosyaları binary'nin içindedir. `api` ve `worker` açılırken migration'ı çalıştırır; Postgres kilidi aynı anda yalnızca birinin çalıştırmasını sağlar. Tablo boşsa seed aynı kilit altında yüklenir. Servis bunlar bitmeden hazır sayılmaz.

**Neden:** Elle yapılacak bir adım kalmaz.

**Elenen seçenek:** Ayrı bir migration container'ı.

### D33. Gözlemlenebilirlik tek container'dır: `grafana/otel-lgtm`
**Karar:** İzler, metrikler ve loglar OTLP ile bu container'a gider. Dashboard repodaki dosyadan yüklenir. İzler kişi başına değil batch başına tutulur. Uygulama ayrıca `/metrics` sunar: gönderim sonucu, retry, 429, belirsiz sonuç, bekleyen iş, AI token'ı ve maliyeti.

**Neden:** Tek container, hızlı açılış ve hazır dashboard şartlarının üçünü de dokümanı doğrulanan tek seçenektir. Grafana açılışın 5 saniyenin altında olduğunu belirtir.

**Elenen seçenekler:**
- Jaeger: metrik saklamaz ve dashboard sunmaz.
- SigNoz: beş container başlatır.
- OpenObserve: tek container'dır, ancak dashboard'un açılışta dosyadan yüklenebildiği doğrulanamadı.

**Bilinen sınır:** Üreticisi bu imajı geliştirme, demo ve test için önerir. Üretimde uygulama değişmeden başka bir OTLP hedefine yönlendirilir.

### D34. Health check'ler
**Karar:** `/livez` yalnızca sürecin ayakta olduğunu söyler. `/readyz` Postgres'i şart koşar. Claude kontrol edilmez.

**Neden:** `/livez` veritabanına baksaydı bir DB kesintisi bütün servisleri yeniden başlatırdı. Claude kesintisi, süren kampanyaların izlenmesini engellememelidir.

## Kapsam dışı

- Kullanıcı hesabı, rol ve çoklu şirket desteği
- Gerçek kişilere veya gerçek provider'lara gönderim
- Farklı kampanyalar arasında aynı metnin tekrarını engellemek. Tekillik kampanya içindedir; aynı kampanya iki kez oluşturulup başlatılırsa mesaj iki kez gider
- Başlatılmış kampanyayı durdurmak
- İleri tarihli gönderim, başarısızları elle yeniden deneme, İngilizce arayüz ve CI
