# Smart Campaign Composer: Kararlar

Bu dosya geçerli son kararları ve kısa nedenlerini içerir. Elenen seçenekler, neden seçilmedikleri ve ölçümler [docs/adr/](docs/adr/) altındadır; ilgili madde kendi dosyasına bağlantı verir.

**Hedef:** Uygulamaya hazır bir spec ve sıralı iş listesi. Kodlama ayrı oturumlarda yapılır.

**Öncelik:** Sistemin yalnızca çalışması değil, güvenli ve güvenilir olması. Gereksiz retry ve gereksiz AI çağrısı maliyettir.

Terimler [GLOSSARY.md](GLOSSARY.md) dosyasındadır.

## Kitle

### D1. Davranışlar key-value satırları olarak tutulur
**Karar:** `customer_behaviors(event_id, customer_id, behavior_type, behavior_key, value_text, value_numeric, occurred_at)`. Bir olayın her özelliği ayrı satırdır; `event_id` aynı olayın satırlarını birleştirir.

**Neden:** Müşterinin analitik verisi sınırsız çeşittedir, sabit kolonlar yetmez. AI hangi özelliği sorgulayacağını önceden bilmediğimiz kurallar üretir; bu yapıda yeni bir özellik, yeni index gerektirmeden hızlı sorgulanır. Değerlerin metin ve sayı olarak ayrılması `"900" > "1200"` gibi metin karşılaştırması hatalarını önler.

**Elenen seçenekler:** [ADR 0001](docs/adr/0001-davranis-verisi-key-value.md)

### D2. AI SQL üretmez, JSON kuralı üretir
**Karar:** İzinli davranış tipleri, özellikler ve operatörler Go kodunda tek katalogdur. Prompt, doğrulama ve seed bu katalogu kullanır. Backend kuralı doğrular ve parametreli SQL'i kendisi kurar.

**Neden:** LLM çıktısı güvenilmeyen girdidir. Tek katalog, AI'a söylenen ile backend'in kabul ettiğinin ayrışmasını önler.

**Elenen seçenekler:** [ADR 0001](docs/adr/0001-davranis-verisi-key-value.md)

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

**Elenen seçenekler:** [ADR 0002](docs/adr/0002-kampanya-basina-tek-template.md)

### D7. SMS metninde ve email konusunda kişiye özel değişken yoktur
**Karar:** `{{first_name}}` gibi değişkenler yalnızca email gövdesinde desteklenir. SMS en fazla 160, email konusu en fazla 80 karakterdir. Aşılırsa kampanya başlatılamaz. Limit AI'a kural olarak verilir, bağlayıcı kontrolü backend yapar.

**Neden:** Ad ve soyad bu alanlarda gerekli değildir. Çıkarılınca uzunluk herkes için aynı olur ve onay anında kesin bilinir. Uzun konu mobil cihazda kesilebilir, bu yüzden uyarmak yerine engellenir.

**Not:** Türkçe karakterler SMS'i 70 karakterlik parçalara bölebilir. Case sınırı 160 karakter olduğu için bu yalnızca maliyet uyarısıdır.

**Elenen seçenekler:** [ADR 0002](docs/adr/0002-kampanya-basina-tek-template.md)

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

### D40. Tekrarı satırın kendi durumu önler
**Karar:** AI çağrısı başlatan her niyet için ekran bir UUIDv7 üretir ve `Idempotency-Key` olarak yollar. Backend bu değeri açtığı satırın ID'si yapar. Ne yapılacağını satırın durumu belirler:

| Gelen istek | Durum | Sonuç |
|---|---|---|
| Aynı key | Üretim sürüyor | Reddedilir, yeni çağrı yok |
| Aynı key | Üretim bitti | Kayıtlı sonuç döner, yeni çağrı yok |
| Tekrar dene | Üretim başarısız | Aynı satır yeniden kuyruğa girer |
| Yeni key | Üretim sürüyor | Reddedilir |
| Yeni key | Üretim bitti | Niyet yenidir, kabul edilir |
| Herhangi biri | Kampanya başlatıldı | Reddedilir; kampanya bir daha değişmez ve gönderilmez |

Yazma optimistic concurrency ile yapılır: kampanya okunur, kontroller bellekte yapılır, sonra tek transaction'da `version` koşullu `UPDATE` ve River işi yazılır. Hiç satır değişmezse iş eklenmez.

Üretim sürerken elle düzenleme, kanal değiştirme ve başlatma da reddedilir. Butonun kapanması yalnızca görsel kolaylıktır.

**Neden:** ID ile kayıt aynı satırda olduğu için ayrışamaz; tekilliği primary key garanti eder. Pazarlamacı aynı talimatı bilerek yeniden isteyebilir. Üretim sırasında düzenlemeye izin verilseydi AI sonucu elle yazılanı ezebilir veya eski metin gönderilebilirdi.

**Diğer katmanlar:** Elle düzenleme `version`, başlatma `status`, River işleri satır durumu, mesajlar `deliveries` satırı ile korunur. Ek key saklanmaz.

**Elenen seçenekler:** [ADR 0014](docs/adr/0014-idempotency-satir-durumu.md)

### D12. Prompt injection'a karşı katmanlı savunma
**Karar:** Backend uzunluk ve biçimi kontrol eder, ilk AI çağrısı kampanya dışı istekleri reddeder. AI'ın veritabanına, araçlara ve kişisel veriye erişimi yoktur. Çıktı yalnızca izinli alanları ve izinli domain'leri içerebilir. Gönderim insan onayı ister.

**Neden:** Prompt kontrolü atlatılabilir. Atlatıldığında da saldırganın yapabileceği bir şey kalmamalıdır.

**Elenen seçenekler:** [ADR 0003](docs/adr/0003-prompt-injection-savunmasi.md)

### D29. Model ayardan seçilir, günlük harcama tavanı vardır
**Karar:** Varsayılan model Claude Opus 5.6, günlük tavan 5 dolardır. Eval Sonnet ve Haiku ile de çalıştırılır; eşikleri geçen modeller arasından seçim yapılır. Tavanı uygulama kendisi hesaplar.

**Neden:** Doğruluk eval ile ölçülmeden ucuz modele geçmek tahmindir. Tavan, limitler aşılsa bile maliyeti sınırlar.

### D35. Bütün LLM'ler Bifrost üzerinden tek formatta çağrılır
**Karar:** Bifrost Go kütüphanesi olarak süreç içinde çalışır ve kendi küçük interface'imizin arkasında durur. Bifrost'un retry'ı kapatılır, retry'ı biz yazarız. Testler aynı interface'in mock halini kullanır.

**Neden:** Provider değişince iş kodu değişmemelidir. Retry tek katmanda olmazsa denemeler çarpılır ve AI maliyeti artar. Bifrost, Claude'un yerleşik JSON şemasını kullanır, ek servis istemez ve Go seçenekleri arasında çok daha yaygındır (24 Aralık 2026'da 10.655 GitHub yıldızı, any-llm-go 163).

**Elenen seçenekler:** [ADR 0004](docs/adr/0004-llm-katmani-bifrost.md)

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
**Karar:** Kampanya durumu ve "alıcıları hazırla" işi aynı transaction'da yazılır. İşleri [River](https://github.com/riverqueue/river) yürütür. Hangfire gibi, uygulamanın kendi veritabanını kullanan açık kaynaklı bir Go kütüphanesidir. Şu işler River'dadır: AI üretimi (D27), alıcı hazırlama, gönderim zinciri (D19), modüller arası durum olayları, temizlik ve izin değiştirici.

**Neden:** İş ile durum [birlikte kaydedilir veya birlikte iptal olur](https://riverqueue.com/docs/transactional-enqueueing). Başlatılan kampanya kaybolmaz. Kendi kuyruğumuzu, outbox tablomuzu ve zamanlayıcımızı yazmayız.

**Kurallar:**
- River bir işi [birden çok kez çalıştırabilir](https://riverqueue.com/docs/reliable-workers). Bütün işler tekrar çalışmaya dayanıklı yazılır.
- River yarıda kalan **işi** tekrar başlatır. Hangi **mesajın** tekrar gönderileceğine D21 ve D22'ye göre bizim kodumuz karar verir. AI'ın yeniden çağrılıp çağrılmayacağına da bizim kodumuz karar verir (D27).
- River çöken bir işi varsayılan olarak [1 saat sonra](https://riverqueue.com/docs/maintenance-services) kurtarır. Bizde gönderim işinin zaman aşımı 30 saniye, kurtarma süresi 60 saniyedir. Alıcı hazırlama işinin zaman aşımı 5 dakikadır.

**Bilinen sınır:** River henüz 1.0 değildir (v0.51.3, 18 Aralık 2026). Sürüm sabitlenir. Karar dokümana dayanır, deneme yapılmadı.

**Elenen seçenekler:** [ADR 0005](docs/adr/0005-river-secildi-nats-cikarildi.md)

### D16. Kişi kaydı `deliveries` tablosudur, NATS kullanılmaz
**Karar:** Her kişi ve kanal için `deliveries` tablosunda bir satır vardır. Bu tablo kime ne olduğunun kaydıdır; işi worker'lara River dağıtır.

**Neden:** NATS yalnızca üç haber taşıyordu. Bunun için ek servis ve outbox gerekirdi.

**Elenen seçenekler:** [ADR 0005](docs/adr/0005-river-secildi-nats-cikarildi.md)

### D39. Temporal kullanılmaz
**Karar:** Gönderim akışı Temporal ile değil, River ve `deliveries` tablosuyla yürür.

**Neden:** Akışta az adım vardır ve işin zor kısımları (limit, izin, tekillik, sayaçlar) yine bizde kalır. Kazancı ek sunucuya değmez.

**Neden seçilmedi:** [ADR 0007](docs/adr/0007-temporal-kullanilmaz.md)

### D17. Kişi bazlı kayıt tutulur, ekran sayaçlardan beslenir
**Karar:** `deliveries` kişi durumunu, `campaign_stats` kanal, sonuç ve neden bazında sayıları tutar. İkisi aynı transaction'da güncellenir. `deliveries` satırları kampanya bittikten 7 gün sonra silinir.

**Neden:** Pazarlamacı tek tek kişileri değil toplamları görmek ister. Ancak worker yarıda çökerse sayaç kime gönderildiğini söyleyemez. Saniyede 100 limiti nedeniyle kişi bazlı kayıt Postgres için düşük bir yüktür.

**Elenen seçenekler:** [ADR 0006](docs/adr/0006-kisi-kaydi-deliveries.md)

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

**Zincir koparsa:** 5 saniyede bir çalışan periyodik iş, bekleyen kişi varsa zinciri yeniden başlatır.

**Bilinen sınırlar:**
- Aynı kanalda paralel gönderim yoktur. Provider yaklaşık 1 saniyeden yavaşsa hız düşer; 3 saniyede yaklaşık 33 mesaj/sn (hesap).
- Worker çökerse o kanal, iş kurtarılana kadar yaklaşık 1 dakika durur.

**Elenen seçenekler:** [ADR 0008](docs/adr/0008-kanal-basina-tek-zincir.md)

### D20. Kanal başına saniyede en fazla 100 mesaj, worker sayısından bağımsızdır
**Karar:** Bütün worker'lar her kanal için veritabanındaki tek satırdan sıra alır. Sıralar 1,05 saniye aralıklıdır ve bir sırada en fazla 100 mesaj gider. Sırasına 50 ms'den fazla geç kalan worker göndermez, yeni sıra alır. Aktif kampanyalar 100 kişilik payı eşit bölüşür.

**Neden:** Worker sayısını artırmak limiti değiştirmemelidir. Limit, alma (claim) anında değil gönderme anında uygulanır, çünkü provider gönderme hızını ölçer. 1 milyon kişilik kampanya kanalı yaklaşık 3 saat doldurur; küçük kampanya bunu beklememelidir.

Limit küçük bir interface'in arkasındadır; trafik çok artarsa yalnızca bu parça değiştirilir.

**Bilinen sınır:** Ağ gecikmesindeki oynama provider'a varış aralığını değiştirebilir. Provider bu durumda 429 döner ve D21 uygulanır.

**Elenen seçenekler:** [ADR 0009](docs/adr/0009-hiz-limiti-postgreste.md)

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

**Elenen seçenekler:** [ADR 0010](docs/adr/0010-retry-ve-belirsiz-sonuc.md)

### D22. Belirsiz sonuç önce provider'a sorulur, bulunamazsa tekrar gönderilir
**Karar:** Sıra şöyledir: önce `deliveries` satırına bakılır, `sent` ise iş biter. `sending` kaldıysa Valkey'deki sonuç kopyasına bakılır. Kopya yoksa provider'a sorulur. Ancak orada da yoksa yeniden gönderilir. Her mesajın kendi `message_id` değeri vardır. Provider'a bu ID ile iki kez sorulur; bulunamazsa aynı ID ile en fazla 2 kez tekrar gönderilir. Mock provider'da sorgu ve tekilleştirme ayrı ayrı kapatılabilir, varsayılan açıktır.

**Sonuç kopyası:** Provider yanıt verince ayrı bir goroutine, batch'in sonuçlarını Valkey'e yazar. Ana akış bunu beklemez ve aynı anda Postgres'e yazar. Kopyanın bulunması kanıttır, bulunmaması "gitmedi" demek değildir.

**Neden:** Nadir durumda çift mesaj, hiç gitmeyen mesajdan iyidir. Sorgu, çift gönderim ihtimalini azaltır. Anahtar batch'e değil kişiye aittir, çünkü çökme sonrası batch'in üyeleri değişir.

**Bilinen sınır:** Sorgu ve tekilleştirme desteği olmayan provider'da çift gönderim tamamen önlenemez.

**Elenen seçenekler:** [ADR 0010](docs/adr/0010-retry-ve-belirsiz-sonuc.md)

### D41. Yardımcı bellek Valkey'dir
**Karar:** Canlı AI metni (D27) ve provider sonuçlarının kopyası (D22) Valkey'de durur. Diske saniyede bir yazılır (AOF `everysec`). Gerçek kayıt her zaman Postgres'tedir.

**Neden:** Redis protokolüyle uyumludur, BSD lisanslıdır ve varsayılan Docker ayarlarıyla çalışır. `docker compose up` her bilgisayarda ek ayar istememelidir.

**Bilinen sınır:** Elektrik kesintisinde son yaklaşık 1 saniyenin kaydı [kaybolabilir](https://valkey.io/topics/persistence/). Bu durumda provider'a sorulur.

**Elenen seçenekler:** [ADR 0016](docs/adr/0016-valkey-secildi.md)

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
**Karar:** AI metni ve gönderim durumu SSE ile gider. Başlatma ve talimatlar normal HTTP isteğidir. Ekran yeniden bağlanınca gönderim durumunu veritabanından, süren AI metnini Valkey'den kaldığı yerden alır. İzlenen kampanyanın sayılarını `api` saniyede bir veritabanından okur.

**Neden:** Akış yalnızca sunucudan ekranadır. SSE, Fiber v3 içinde yerleşiktir ve tarayıcı kopunca kendisi yeniden bağlanır.

**Bilinen sınır:** HTTP/2 yoksa tarayıcı, domain başına tüm sekmelerde toplam 6 bağlantı açar.

**Elenen seçenekler:** [ADR 0011](docs/adr/0011-canli-ekran-sse.md)

### D27. AI üretimi River işidir, canlı metin Valkey'den akar
**Karar:** AI'ı `worker` çağırır. Üretim satırı, kampanya kilidi ve River işi aynı transaction'da yazılır. `worker` gelen metni bir Valkey Stream'ine, tamamlanan ham yanıtı doğrulamadan önce Postgres'e yazar. `api` yalnızca Valkey'den okuyup ekrana iletir.

**Neden:** Sekme kapansa veya `api` çökse de üretim sürer; pazarlamacı döndüğünde sonucu hazır bulur. Parası ödenmiş yanıt kaybolmaz.

**Çökmeden sonra sıra:** Postgres'te ham yanıt varsa oradan, yoksa Valkey'de tamamlanmış yanıt varsa oradan devam edilir. İkisi de yoksa AI otomatik olarak en fazla bir kez daha çağrılır.

**Tekrar dene:** Başarısız üretimi aynı satırla yeniden kuyruğa koyar. Yanıt kayıtlıysa ve sorun yanıtta değilse AI çağrılmaz.

**Valkey kapalıysa:** Üretim durmaz. Canlı metin görünmez, sonuç bitince Postgres'ten gelir.

**Bilinen sınır:** `worker`, AI yazarken çökerse yarım yanıt kullanılamaz ve ikinci çağrının parası ödenir. Claude'un kopan akışına [yeniden bağlanma yolu bulunamadı](https://platform.claude.com/docs/en/build-with-claude/streaming).

**Elenen seçenekler:** [ADR 0015](docs/adr/0015-ai-uretimi-river-valkey.md)

## Test

### D28. Testler mock LLM, eval gerçek Claude kullanır
**Karar:** `make test` API key istemez. `make eval` yaklaşık 40 Türkçe örneği gerçek Claude'a yollar. Kural örneklerinde seçilen müşteriler karşılaştırılır. İçerikte limit, indirim oranı ve yasak değişken; ayrıca prompt injection örnekleri kontrol edilir. Eşikler: güvenlik %100, kural doğruluğu en az %90.

**Neden:** Testler ücretsiz ve tekrarlanabilir olmalıdır. Aynı kitle farklı JSON'larla yazılabildiği için metin karşılaştırması yanlış hata verirdi.

**Test ortamı:** `make test` gerçek Postgres ve Valkey'i geçici container'da açar. Testler bitince container, ağ ve volume'lar silinir; test süreci çökse bile temizlik ayrı bir yardımcı container (Ryuk) tarafından yapılır.

**Kanıtlanacak durumlar:**
- Worker gönderim ortasında ölünce kimse kaybolmaz; mock'un tekilleştirmesi açıkken kimse iki mesaj almaz.
- 5 worker birlikte çalışırken kanal saniyede 100 mesajı aşmaz.
- `Retry-After` iki formatta da uygulanır.
- İzni gönderimden önce kapanan kişiye mesaj gitmez.
- Hazırlama işi iki kez çalışınca kampanya iki kez başlamaz.
- `api` veya `worker` AI üretimi sırasında ölünce sonuç kaybolmaz; AI en fazla iki kez çağrılır.

**Neden gerçek servisler:** Bu hataların çoğu sahte veritabanında görünmez.

## Platform

### D31. Servisler
**Karar:** `web`, `api`, `worker`, `mock-provider`, `postgres`, `valkey`, `otel-lgtm`. `api` ve `worker` aynı Go kodundan iki ayrı süreçtir.

**Neden:** Uzun süren işler HTTP isteklerini etkilemez ve worker sayısı ayrı artırılabilir. AI üretimi ile gönderim ayrı River kuyruklarındadır, biri diğerini bekletmez.

### D38. Kod modular monolith olarak düzenlenir
**Karar:** Dört modül vardır: `audience`, `composer`, `campaign`, `delivery`. Her modülün kendi Postgres şeması ve migration'ları vardır. Modüller birbirini yalnızca `contracts` paketinden ve River işi olarak taşınan olaylardan tanır. Gizli kod Go'nun `internal/` kuralıyla, import yönü ayrıca testle korunur.

**Neden:** Kod büyüdükçe parçalar bağımsız değiştirilebilmeli ve test edilebilmelidir. Sınırı derleyici korursa gözden kaçmaz. Bir modülü sonradan ayrı servise çıkarmak yeniden yazmak gerektirmez.

**Elenen seçenekler:** [ADR 0012](docs/adr/0012-modular-monolith.md)

### D32. Migration ve seed Go kodundan, servis açılırken çalışır
**Karar:** Migration dosyaları binary'nin içindedir. `api` ve `worker` açılırken migration'ı çalıştırır; Postgres kilidi aynı anda yalnızca birinin çalıştırmasını sağlar. Tablo boşsa seed aynı kilit altında yüklenir. Servis bunlar bitmeden hazır sayılmaz.

**Neden:** Elle yapılacak bir adım kalmaz.

**Elenen seçenekler:** [ADR 0013](docs/adr/0013-ek-container-eklenmez.md)

### D33. Gözlemlenebilirlik tek container'dır: `grafana/otel-lgtm`
**Karar:** İzler, metrikler ve loglar OTLP ile bu container'a gider. Dashboard repodaki dosyadan yüklenir. İzler kişi başına değil batch başına tutulur. Uygulama ayrıca `/metrics` sunar: gönderim sonucu, retry, 429, belirsiz sonuç, bekleyen iş, AI token'ı ve maliyeti.

**Neden:** Tek container, hızlı açılış ve hazır dashboard şartlarının üçünü de dokümanı doğrulanan tek seçenektir. Grafana açılışın 5 saniyenin altında olduğunu belirtir.

**Bilinen sınır:** Üreticisi bu imajı geliştirme, demo ve test için önerir. Üretimde uygulama değişmeden başka bir OTLP hedefine yönlendirilir.

**Elenen seçenekler:** [ADR 0013](docs/adr/0013-ek-container-eklenmez.md)

### D34. Health check'ler
**Karar:** `/livez` yalnızca sürecin ayakta olduğunu söyler. `/readyz` Postgres'i şart koşar. Valkey ve Claude kontrol edilmez.

**Neden:** `/livez` veritabanına baksaydı bir DB kesintisi bütün servisleri yeniden başlatırdı. Claude veya Valkey kesintisi, süren kampanyaların gönderimini ve izlenmesini engellememelidir.

## Kapsam dışı

- Kullanıcı hesabı, rol ve çoklu şirket desteği
- Gerçek kişilere veya gerçek provider'lara gönderim
- Farklı kampanyalar arasında aynı metnin tekrarını engellemek. Tekillik kampanya içindedir; aynı kampanya iki kez oluşturulup başlatılırsa mesaj iki kez gider
- Başlatılmış kampanyayı durdurmak
- İleri tarihli gönderim, başarısızları elle yeniden deneme, İngilizce arayüz ve CI
