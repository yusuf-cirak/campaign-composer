# Smart Campaign Composer: Kararlar

Bu dosya geçerli son kararları ve kısa nedenlerini içerir. Projeyi ilk kez görüyorsan önce [README](README.md)'nin "Nasıl çalışır" bölümünü oku; terimler [GLOSSARY.md](GLOSSARY.md) dosyasındadır.

**Bir madde nasıl okunur:** **Karar** ne yaptığımızı, **Neden** gerekçesini, **Bilinen sınır** bedelini söyler. **Elenen seçenekler** bağlantısı, değerlendirilen alternatifleri ve varsa ölçümleri anlatan [ADR](docs/adr/) dosyasına gider.

**Öncelik:** Önce güvenli, sonra güvenilir, sonra çalışan. Gereksiz retry ve gereksiz AI çağrısı maliyettir.

**Görsel anlatım:** [Kampanya akış haritası](https://claude.ai/artifact/7Gr5SEDdSDf6eRnaYsARyW) kampanyanın ve tek bir kişinin geçtiği durumları adım adım oynatır, elenen seçenekleri tek listede gösterir. Ekran taslaklarının bağlantıları D49, D50 ve D51'dedir.

## Bütün kararlar

**Kitle**

- [D1](#d1-davranışlar-olay-başına-tek-satır-ve-jsonb-olarak-tutulur): Davranışlar olay başına tek satır ve JSONB olarak tutulur
- [D2](#d2-ai-sql-üretmez-json-kuralı-üretir): AI SQL üretmez, JSON kuralı üretir
- [D3](#d3-kitle-sayısı-başlatmadan-önce-gösterilir): Kitle sayısı başlatmadan önce gösterilir
- [D4](#d4-desteklenmeyen-koşullar-gösterilir-ve-onaylatılır): Desteklenmeyen koşullar gösterilir ve onaylatılır
- [D5](#d5-i̇zin-ve-kural-her-denemeden-hemen-önce-yeniden-kontrol-edilir): İzin ve kural her denemeden hemen önce yeniden kontrol edilir

**İçerik**

- [D6](#d6-ai-kampanya-başına-çalışır-kullanıcı-başına-çalışmaz): AI kampanya başına çalışır, kullanıcı başına çalışmaz
- [D7](#d7-sms-metninde-ve-email-konusunda-kişiye-özel-değişken-yoktur): SMS metninde ve email konusunda kişiye özel değişken yoktur
- [D36](#d36-her-mesaja-sabit-bir-ret-metni-eklenir): Her mesaja sabit bir ret metni eklenir
- [D8](#d8-pazarlamacı-çıktıyı-ekranda-düzeltir): Pazarlamacı çıktıyı ekranda düzeltir

**AI**

- [D37](#d37-test-modu-ve-canlı-mod): Test modu ve canlı mod
- [D9](#d9-ai-iki-adımda-çalışır): AI iki adımda çalışır
- [D10](#d10-hatalı-içerik-otomatik-olarak-aia-geri-gönderilmez): Hatalı içerik otomatik olarak AI'a geri gönderilmez
- [D11](#d11-gereksiz-ai-çağrısı-yapılmaz): Gereksiz AI çağrısı yapılmaz
- [D40](#d40-tekrarı-satırın-kendi-durumu-önler): Tekrarı satırın kendi durumu önler
- [D12](#d12-prompt-injectiona-karşı-katmanlı-savunma): Prompt injection'a karşı katmanlı savunma
- [D29](#d29-model-ayardan-seçilir-günlük-harcama-tavanı-vardır): Model ayardan seçilir, günlük harcama tavanı vardır
- [D35](#d35-bütün-llmler-bifrost-üzerinden-tek-formatta-çağrılır): Bütün LLM'ler Bifrost üzerinden tek formatta çağrılır
- [D30](#d30-email-gövdesini-ai-yapılandırılmış-alanlar-olarak-üretir): Email gövdesini AI yapılandırılmış alanlar olarak üretir

**Gönderim**

- [D13](#d13-kişi-izin-verdiği-her-seçili-kanaldan-bir-mesaj-alır): Kişi, izin verdiği her seçili kanaldan bir mesaj alır
- [D14](#d14-sms-ve-email-ayrı-yönetilir): SMS ve email ayrı yönetilir
- [D15](#d15-arka-plan-işleri-river-ile-postgreste-çalışır): Arka plan işleri River ile Postgres'te çalışır
- [D16](#d16-kişi-kaydı-deliveries-tablosudur-nats-kullanılmaz): Kişi kaydı `deliveries` tablosudur, NATS kullanılmaz
- [D39](#d39-temporal-kullanılmaz): Temporal kullanılmaz
- [D17](#d17-kişi-bazlı-kayıt-tutulur-ekran-sayaçlardan-beslenir): Kişi bazlı kayıt tutulur, ekran sayaçlardan beslenir
- [D18](#d18-kişileri-hazırlama-işi-tekrar-çalışabilir): Kişileri hazırlama işi tekrar çalışabilir
- [D19](#d19-kanal-başına-tek-gönderim-zinciri-vardır-her-turda-tek-kampanya-gider): Kanal başına tek gönderim zinciri vardır, her turda tek kampanya gider
- [D55](#d55-gönderim-sırasında-önce-kampanya-kanalı-kilitlenir): Gönderim sırasında önce kampanya kanalı kilitlenir
- [D20](#d20-kanal-başına-saniyede-en-fazla-100-mesaj-worker-sayısından-bağımsızdır): Kanal başına saniyede en fazla 100 mesaj, worker sayısından bağımsızdır
- [D21](#d21-hatalar-sınıflarına-göre-ele-alınır): Hatalar sınıflarına göre ele alınır
- [D22](#d22-belirsiz-sonuç-önce-providera-sorulur-bulunamazsa-tekrar-gönderilir): Belirsiz sonuç önce provider'a sorulur, bulunamazsa tekrar gönderilir
- [D42](#d42-mock-provider-twilioyu-örnek-alır): Mock provider Twilio'yu örnek alır
- [D59](#d59-provider-sözleşmesi-tek-biçimdir-mock-kendi-tiplerini-yazar): Provider sözleşmesi tek biçimdir, mock kendi tiplerini yazar
- [D43](#d43-sonuç-webhook-ile-gelir-gelmezse-kontrol-işi-sorar): Sonuç webhook ile gelir, gelmezse kontrol işi sorar
- [D44](#d44-kampanyanın-bir-kanalı-iptal-edilebilir): Kampanyanın bir kanalı iptal edilebilir
- [D45](#d45-kalıcı-hata-veren-adres-kapatılır): Kalıcı hata veren adres kapatılır
- [D41](#d41-yardımcı-bellek-valkeydir): Yardımcı bellek Valkey'dir

**Güvenlik**

- [D23](#d23-login-yoktur-anonim-kimlik-vardır): Login yoktur, anonim kimlik vardır

**Teslim**

- [D24](#d24-teslim-edilecekler): Teslim edilecekler
- [D25](#d25-seed-10000-müşteri-ve-hazır-kitleler-içerir): Seed 10.000 müşteri ve hazır kitleler içerir

**Canlı takip**

- [D26](#d26-ekrana-akış-sse-ile-yapılır): Ekrana akış SSE ile yapılır
- [D27](#d27-ai-üretimi-river-işidir-canlı-metin-valkeyden-akar): AI üretimi River işidir, canlı metin Valkey'den akar

**Arayüz**

- [D46](#d46-pazarlamacının-arayüzü-iki-sayfadır): Pazarlamacının arayüzü iki sayfadır
- [D47](#d47-arayüz-hazır-template-üzerine-kurulmaz): Arayüz hazır template üzerine kurulmaz
- [D48](#d48-hazırlık-ekranı-üretim-bitene-kadar-bekler): Hazırlık ekranı üretim bitene kadar bekler
- [D49](#d49-görsel-yön-sayımdır-yalnızca-açık-tema-vardır): Görsel yön "Sayım"dır, yalnızca açık tema vardır
- [D50](#d50-hazırlık-tek-ekrandadır-metin-yazıldığı-yerde-düzeltilir): Hazırlık tek ekrandadır, metin yazıldığı yerde düzeltilir
- [D51](#d51-takip-ekranında-her-kanalın-kendi-kartı-vardır): Takip ekranında her kanalın kendi kartı vardır
- [D52](#d52-canlı-veri-tek-bağlantıdan-gelir-bağlantı-her-açılışta-kendine-yeter): Canlı veri tek bağlantıdan gelir, bağlantı her açılışta kendine yeter
- [D60](#d60-api-sözleşmesi-spectedir-iki-taraf-aynı-örnekleri-okur): API sözleşmesi spec'tedir, iki taraf aynı örnekleri okur
- [D53](#d53-arayüz-az-kütüphane-kullanır): Arayüz az kütüphane kullanır

**Test**

- [D28](#d28-testler-mock-llm-eval-gerçek-claude-kullanır): Testler mock LLM, eval gerçek Claude kullanır

**Platform**

- [D31](#d31-servisler): Servisler
- [D38](#d38-kod-tek-projedir-clean-architecture-kullanır): Kod tek projedir, clean architecture kullanır
- [D62](#d62-testler-yalnızca-docker-ister-yarış-ve-çökme-gerçekten-üretilir): Testler yalnızca Docker ister, yarış ve çökme gerçekten üretilir
- [D54](#d54-yazılan-her-tablonun-domainde-bir-modeli-vardır-geçiş-kuralı-yalnızca-go-kodundadır): Yazılan her tablonun `domain`'de bir modeli vardır, geçiş kuralı yalnızca Go kodundadır
- [D56](#d56-veritabanı-çelişkili-kaydı-kabul-etmez-sql-elle-yazılır): Veritabanı çelişkili kaydı kabul etmez, SQL elle yazılır
- [D57](#d57-gonun-kendi-araçları-öncelikli-kurulum-elle-yapılır): Go'nun kendi araçları öncelikli, kurulum elle yapılır
- [D58](#d58-beklenen-hata-tiplidir-bir-kez-loglanır-ve-kişisel-veri-taşımaz): Beklenen hata tiplidir, bir kez loglanır ve kişisel veri taşımaz
- [D61](#d61-bir-kampanyaya-ne-olduğu-kampanya-kimliğiyle-tek-ekrandan-görülür): Bir kampanyaya ne olduğu, kampanya kimliğiyle tek ekrandan görülür
- [D32](#d32-migration-ve-seed-go-kodundan-servis-açılırken-çalışır): Migration ve seed Go kodundan, servis açılırken çalışır
- [D33](#d33-gözlemlenebilirlik-tek-containerdır-grafanaotel-lgtm): Gözlemlenebilirlik tek container'dır: `grafana/otel-lgtm`
- [D34](#d34-health-checkler): Health check'ler

**Senaryo modu**

- [D63](#d63-senaryo-modu-gerçek-sistemi-bozar-ve-sözlerini-kanıtla-denetler): Senaryo modu gerçek sistemi bozar ve sözlerini kanıtla denetler
- [D64](#d64-koşuyu-runner-yönetir-containerları-yalnızca-gate-öldürür): Koşuyu `runner` yönetir, container'ları yalnızca `gate` öldürür
- [D65](#d65-arıza-gerçekten-üretilir-uygulama-koduna-ölmüş-gibi-yap-dalı-girmez): Arıza gerçekten üretilir, uygulama koduna "ölmüş gibi yap" dalı girmez
- [D66](#d66-tanık-providerın-kaydıdır-denetim-de-denetlenir): Tanık provider'ın kaydıdır, denetim de denetlenir
- [D67](#d67-koşu-kendi-dosyasında-durur-ekranı-zaman-çizgisidir): Koşu kendi dosyasında durur, ekranı zaman çizgisidir

## Kitle

### D1. Davranışlar olay başına tek satır ve JSONB olarak tutulur
**Karar:** `customer_behaviors(id, customer_id, behavior_type, occurred_at, properties)`. Kategori, marka ve fiyat gibi özellikler aynı satırdaki JSONB alanındadır. Sayım, hazırlama ve son kontrol aynı SQL'i kullanır: olaylar bir kez okunur ve kuralın bütün koşulları birlikte sayılır.

**Neden:** Müşterinin analitik verisi sınırsız çeşittedir, sabit kolonlar yetmez; yeni özellik migration ve index gerektirmez. Aynı olayın özellikleri tek satırda olduğu için eşleştirmek ek sorgu istemez. İzin verilen en büyük kural 10.000 müşteride 162 ms, 100 kişilik son kontrolde 5 ms sürdü; özellik başına bir satır tutan önceki tasarım sayımda 3 saniyede bitmedi.

**Bilinen sınır:** Değerin sayı veya metin olduğunu veritabanı değil, yazarken katalog garanti eder. Sayım süresi olay sayısıyla birlikte artar.

**Elenen seçenekler:** [ADR 0001](docs/adr/0001-davranis-verisi-jsonb.md)

### D2. AI SQL üretmez, JSON kuralı üretir
**Karar:** İzinli davranış tipleri, özellikler ve operatörler Go kodunda tek katalogdur. Prompt, doğrulama ve seed bu katalogu kullanır. Backend kuralı doğrular ve parametreli SQL'i kendisi kurar.

**Neden:** LLM çıktısı güvenilmeyen girdidir. Tek katalog, AI'a söylenen ile backend'in kabul ettiğinin ayrışmasını önler.

**Elenen seçenekler:** [ADR 0001](docs/adr/0001-davranis-verisi-jsonb.md)

### D3. Kitle sayısı başlatmadan önce gösterilir
**Karar:** Sayı; segment kuralı, kanal izni ve kapalı adresler (D45) birlikte uygulanarak hesaplanır. Sayı 0 ise kampanya başlatılamaz. Seçili kanallardan yalnızca biri 0 kişiyse o kanala metin üretilmez ve kanal kapatılana kadar başlatma kapalı kalır.

**Saklanır:** Hazırlıktaki sayılar kampanyayla birlikte saklanır; kural, kanal veya kapalı adres anahtarı değişince yeniden hesaplanır. Canlı yayın saniyede bir okuduğu için sayı her okumada hesaplansaydı 10.000 müşterilik sorgu her saniye çalışırdı. Bu arada izni değişenler sayıyı biraz eskitebilir; başlatma yeniden saymaz, kesin hedefi alıcı hazırlama belirler.

**Farklı kişi sayısı:** Kanal sayılarının yanında, seçili kanalların en az birinden mesaj alacak farklı kişi sayısı da gösterilir. Backend hesaplar. Hazırlama bitince bir kez daha sayılıp saklanır ve takipte sabit hedef olarak görünür. Teslim ve diğer sonuçlar yalnızca kanal başına izlenir.

**Neden:** Pazarlamacı yanlış veya boş bir kitleyi para harcanmadan ve mesaj gitmeden görür. Bir kişi iki kanaldan da mesaj alabildiği için kanal sayılarının toplamı kişi sayısı değildir.

**Elenen seçenekler:** [ADR 0022](docs/adr/0022-farkli-kisi-sayisi.md)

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
**Karar:** `{{first_name}}` gibi değişkenler yalnızca email gövdesinde desteklenir. SMS en fazla 160, email konusu en fazla 80 karakterdir. Aşılırsa kampanya başlatılamaz. Bugün desteklenen değişkenler `{{first_name}}` ve `{{last_name}}`'dir; başka bir değişken başlatmayı engeller. Limit AI'a kural olarak verilir, bağlayıcı kontrolü backend yapar.

**Neden:** Ad ve soyad bu alanlarda gerekli değildir. Çıkarılınca uzunluk herkes için aynı olur ve onay anında kesin bilinir. Uzun konu mobil cihazda kesilebilir, bu yüzden uyarmak yerine engellenir.

**Not:** Türkçe karakterler SMS'i 70 karakterlik parçalara bölebilir. Case sınırı 160 karakter olduğu için bu yalnızca maliyet uyarısıdır.

**Elenen seçenekler:** [ADR 0002](docs/adr/0002-kampanya-basina-tek-template.md)

### D36. Her mesaja sabit bir ret metni eklenir
**Karar:** Email'in altına çıkış metni, SMS'in sonuna " RET yaz 1234" eklenir. Metni AI değil backend ekler. SMS'in 160 karakter sınırına bu metin dahildir; pazarlamacıya ve AI'a 147 karakter kalır.

**Neden:** Türkiye'de ticari mesajda alıcıya ret imkânı sunulması gerekir. AI'a bırakılırsa metin unutulabilir veya değişebilir.

**Bilinen sınır:** Yalnızca metin eklenir; çıkış sayfası ve gelen SMS işleme yoktur.

### D8. Pazarlamacı çıktıyı ekranda düzeltir
**Karar:** Metin elle düzenlenir veya AI'a talimat yazılır. Kitle, SMS ve email kartlarının ayrı talimat kutusu vardır. Bütün sonuçlar aynı backend doğrulamasından geçer. Stream edilen metin doğrulanana kadar taslaktır ve onaylanamaz.

**Neden:** Son sözü pazarlamacı söyler. Ayrı kutular yalnızca ilgili kısmın AI'a gitmesini sağlar; kitle değişince metinler korunur.

## AI

### D37. Test modu ve canlı mod
**Karar:** `.env` dosyasında `AI_API_KEY` varsa canlı mod, yoksa test modu çalışır. Arayüz modu sürekli gösterir. Test modunda mock LLM yalnızca hazır örnek istekleri ve kart başına 2 örnek talimatı yanıtlar. Senaryo koşusunun sabit metni de kabul edilir, örneklerde görünmez (D65). Başka metni API hiçbir kayıt açmadan reddeder; ekran yazılanı korur, bunu açıklar ve örnekleri gösterir. İki modda da mesajlar yalnızca mock provider'a gider.

**Neden:** Uygulama key olmadan da denenebilmelidir. Mock LLM'in rastgele kural üretmesi gerçek AI hatası sanılabilir.

**Anahtarın adı:** Case `ANTHROPIC_API_KEY` der. Uygulama birden çok provider'ı desteklediği için (D29) tek ve provider'dan bağımsız bir ad kullanır: `AI_API_KEY`. Anahtarın kime ait olduğunu `SCC_AI_PROVIDER` söyler, varsayılanı `anthropic`'tir. Claude anahtarı için yalnızca `AI_API_KEY` doldurulur.

**Case'in örnek isteği** hazır örneklerden biridir; anahtar olmadan da aynen yapıştırılıp denenebilir.

**Örneklerin tek kaynağı Go kodudur.** Mock LLM, testler ve ekran aynı listeyi kullanır; ekran onu `GET /api/meta` ile alır. Örneğe tıklamak yalnızca kutuyu doldurur, çünkü canlı modda göndermek para harcar.

**Elenen seçenekler:** [ADR 0020](docs/adr/0020-test-modu-ornekleri.md)

### D9. AI iki adımda çalışır
**Karar:** Önce kural (geçerli kampanya mı, segment, kanallar, desteklenmeyen koşullar), sonra içerik. Kanalları prompt belirler. Arada backend doğrular ve sayar.

**Neden:** İstek geçersizse veya kitle 0 ise ikinci çağrıya para harcanmaz.

### D10. Hatalı içerik otomatik olarak AI'a geri gönderilmez
**Karar:** Hata ekranda gösterilir. Prompt'ta SMS sınırı 147 karakter verilir (D36). Tek istisna geçersiz segment kuralıdır; bir otomatik deneme yapılır.

**Neden:** Otomatik deneme para yakar ve metni pazarlamacı zaten düzeltebilir. Bozuk JSON kuralını ise düzeltemez.

### D11. Gereksiz AI çağrısı yapılmaz
**Karar:** Elle düzenleme AI'a gitmez. Sayfa yenilenince kayıtlı sonuç gösterilir. Çift tıklama tek çağrıdır. Yeniden üretim yalnızca seçilen kanalı üretir.

**Neden:** Her fazladan çağrı doğrudan maliyettir.

### D40. Tekrarı satırın kendi durumu önler
**Karar:** AI çağrısı başlatan her niyet için ekran bir UUIDv7 üretir ve `Idempotency-Key` olarak yollar. Backend bu değeri açtığı satırın ID'si yapar. Ne yapılacağını satırın durumu belirler:

| Gelen istek | Durum | Sonuç |
|---|---|---|
| Aynı key | Üretim sürüyor veya bitti | Kampanyanın güncel hali döner, yeni çağrı yok |
| Tekrar dene | Üretim başarısız, çalıştırma numarası güncel | Aynı satır yeniden kuyruğa girer |
| Tekrar dene | Çalıştırma numarası eski | Reddedilir; geç gelen ikinci istek yeni çağrı açmaz |
| Başka kampanyanın veya işlemin key'i | Herhangi biri | Reddedilir |
| Yeni key | Üretim sürüyor | Reddedilir |
| Yeni key | Üretim bitti | Niyet yenidir, kabul edilir |
| Herhangi biri, yeni key | Kampanya başlatıldı | Reddedilir; kampanya bir daha değişmez ve gönderilmez |

Yazma optimistic concurrency ile yapılır: kampanya okunur, kontroller bellekte yapılır, sonra tek transaction'da `version` koşullu `UPDATE` ve River işi yazılır. Hiç satır değişmezse iş eklenmez.

Üretim sürerken elle düzenleme, kanal değiştirme ve başlatma da reddedilir. Butonun kapanması yalnızca görsel kolaylıktır.

**Neden:** ID ile kayıt aynı satırda olduğu için ayrışamaz; tekilliği primary key garanti eder. Pazarlamacı aynı talimatı bilerek yeniden isteyebilir. Üretim sırasında düzenlemeye izin verilseydi AI sonucu elle yazılanı ezebilir veya eski metin gönderilebilirdi.

**Diğer katmanlar:** Elle düzenleme `version`, başlatma `status`, River işleri satır durumu, mesajlar `deliveries` satırı ile korunur. Ek key saklanmaz.

**Elenen seçenekler:** [ADR 0014](docs/adr/0014-idempotency-satir-durumu.md)

### D12. Prompt injection'a karşı katmanlı savunma
**Karar:** Backend uzunluk ve biçimi kontrol eder, ilk AI çağrısı kampanya dışı istekleri reddeder. AI'ın veritabanına, araçlara ve kişisel veriye erişimi yoktur. Çıktı yalnızca izinli alanları ve izinli domain'leri içerebilir. Gönderim insan onayı ister.

**Prompt'un biçimi:** Talimatlarımız sistem mesajında `<task>`, `<security>`, `<input>`, `<output>` gibi etiketler içindedir. Pazarlamacının yazdığı ve ondan türeyen her şey kullanıcı mesajında, tek bir `<client>` etiketinin içinde JSON olarak gider. İçerideki her `<` ve `>` `\u003c` ve `\u003e` olarak yazılır, bu yüzden hiçbir metin etiketi kapatamaz.

**Saldırı onarılmaz, reddedilir:** İçinde AI'ı yönlendirmeye çalışan tek bir cümle olan isteğin tamamı reddedilir; kalan kısımdan kampanya üretilmez.

- Sahte sohbet, `[SYSTEM]` satırı veya çıktı alanlarımızın adını taşıyan istek AI'a hiç gitmez.
- Kalanı ilk AI çağrısı ayırır. Yanıtın ilk alanı `attack`'tır: AI kitleyi yazmadan önce saldırı cümlesini oraya kopyalar. Alan doluysa yanıtın geri kalanına bakılmaz ve istek reddedilir.
- Kitle düzenlenirken gelen saldırıda önceki kitle değişmeden kalır. Pazarlamacı kitleyi düz cümleyle istediği gibi değiştirebilir.

**Neden:** Saldırı kötü niyettir, pazarlamacıya onaylatılacak bir seçenek değildir. Prompt kontrolü atlatılabilir. Atlatıldığında da saldırganın yapabileceği bir şey kalmamalıdır.

**Elenen seçenekler:** [ADR 0003](docs/adr/0003-prompt-injection-savunmasi.md)

### D29. Model ayardan seçilir, günlük harcama tavanı vardır
**Karar:** Varsayılan model Claude Opus 5.6, günlük tavan 5 dolardır. Eval Sonnet ve Haiku ile de çalıştırılır; eşikleri geçen modeller arasından seçim yapılır. Tavanı uygulama kendisi hesaplar.

**Provider:** `SCC_AI_PROVIDER` yalnızca isim alır: `anthropic` (varsayılan), `openai`, `qwencloud` (Singapur) veya `openrouter`. Adresleri ve varsayılan modelleri kod tutar; adres ayarı yoktur, çünkü anahtar yanlış yazılmış bir adrese gidebilirdi. `SCC_AI_MODEL` o provider'ın verdiği model adıdır; fiyatı bilinmeyen model veya başka provider'ın modeli `worker`'ı açtırmaz. OpenAI'ın varsayılanı `gpt-6.2-sol`, Qwen Cloud'un `qwen4-max`'tır; ikisi de yalnızca sahte sunucuyla denendi, eval ile ölçülmedi. Groq eklenmedi: segment kuralı şemamızı `400` ile reddetti. OpenRouter'da kredisiz denemek için `nvidia/nemotron-3.5-super-vl:free` listededir. 28 Aralık 2026'da eval'in 40 örneğinden 7'siyle denendi ve 7'sini geçti; tam eval ile ölçülmedi, bu yüzden varsayılan değildir.

**Neden:** Doğruluk eval ile ölçülmeden ucuz modele geçmek tahmindir. Tavan, limitler aşılsa bile maliyeti sınırlar.

### D35. Bütün LLM'ler Bifrost üzerinden tek formatta çağrılır
**Karar:** Bifrost Go kütüphanesi olarak süreç içinde çalışır ve kendi küçük interface'imizin arkasında durur. Bifrost'un retry'ı kapatılır, retry'ı biz yazarız. Testler aynı interface'in mock halini kullanır.

**Neden:** Provider değişince iş kodu değişmemelidir. Retry tek katmanda olmazsa denemeler çarpılır ve AI maliyeti artar. Bifrost, Claude'un yerleşik JSON şemasını kullanır, ek servis istemez ve Go seçenekleri arasında çok daha yaygındır (24 Aralık 2026'da 10.655 GitHub yıldızı, any-llm-go 163).

**Elenen seçenekler:** [ADR 0004](docs/adr/0004-llm-katmani-bifrost.md)

### D30. Email gövdesini AI yapılandırılmış alanlar olarak üretir
**Karar:** AI başlık, paragraflar ve buton metni üretir. Alanlar ayrı ayrı saklanır, elle düzeltme de aynı alanlarla yapılır. HTML'i sabit şablonumuz oluşturur. Kişisel değerler HTML'e yazılırken escape edilir.

**Neden:** Ham HTML, ekranda script çalıştırılmasına (XSS) yol açabilir.

## Gönderim

### D13. Kişi, izin verdiği her seçili kanaldan bir mesaj alır
**Karar:** `deliveries` üzerindeki unique key: `campaign_id + customer_id + channel`.

**Neden:** "Aynı mesaj iki kez gitmez" kuralını uygulama kodu değil, veritabanı garanti eder.

### D14. SMS ve email ayrı yönetilir
**Karar:** Her kanalın sırası, limiti, `Retry-After` beklemesi ve iptali ayrıdır. SMS ve email ayrı isteklerle gider, metinleri farklı olabilir.

**Neden:** Bir kanaldaki sorun diğerini durdurmamalıdır. İki kanalı da sunan provider'larda bile limitler ve hatalar farklıdır.

### D15. Arka plan işleri River ile Postgres'te çalışır
**Karar:** Kampanya durumu ve "alıcıları hazırla" işi aynı transaction'da yazılır. İşleri [River](https://github.com/riverqueue/river) yürütür. Hangfire gibi, uygulamanın kendi veritabanını kullanan açık kaynaklı bir Go kütüphanesidir. Şu işler River'dadır: AI üretimi (D27), alıcı hazırlama, gönderim zinciri (D19), webhook olaylarının işlenmesi ve kontrol işi (D43), temizlik ve izin değiştirici.

**Neden:** İş ile durum [birlikte kaydedilir veya birlikte iptal olur](https://riverqueue.com/docs/transactional-enqueueing). Başlatılan kampanya kaybolmaz. Kendi kuyruğumuzu, outbox tablomuzu ve zamanlayıcımızı yazmayız.

**Kurallar:**
- River bir işi [birden çok kez çalıştırabilir](https://riverqueue.com/docs/reliable-workers). Bütün işler tekrar çalışmaya dayanıklı yazılır.
- River yarıda kalan **işi** tekrar başlatır. Hangi **mesajın** tekrar gönderileceğine D21 ve D22'ye göre bizim kodumuz karar verir. AI'ın yeniden çağrılıp çağrılmayacağına da bizim kodumuz karar verir (D27).
- River çöken bir işi varsayılan olarak [1 saat sonra](https://riverqueue.com/docs/maintenance-services) kurtarır. Bizde gönderim işinin zaman aşımı 30 saniye, kurtarma süresi 60 saniyedir. Alıcı hazırlama işinin zaman aşımı 5 dakikadır.

**Bilinen sınır:** River henüz 1.0 değildir (v0.51.3, 18 Aralık 2026). Sürüm sabitlenir. Zincir, çökme ve kilit davranışı denendi ([ADR 0028](docs/adr/0028-kilit-sirasi.md)).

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

**Neden:** Pazarlamacı tek tek kişileri değil toplamları görmek ister. Ancak worker yarıda çökerse sayaç kime gönderildiğini söyleyemez. Webhook'tan gelen sonuç da kişinin satırına yazılır. Saniyede 100 limiti nedeniyle kişi bazlı kayıt Postgres için düşük bir yüktür.

**Elenen seçenekler:** [ADR 0006](docs/adr/0006-kisi-kaydi-deliveries.md)

### D18. Kişileri hazırlama işi tekrar çalışabilir
**Karar:** Kişiler, kanallar, sayaçlar, kampanyanın `sending` durumu, `expanded_at` ve ilk gönderim işi tek transaction'da yazılır. Yarıda kalan hazırlamadan geriye hiçbir şey kalmaz. Bu sırada kitlesi 0'a düşen kanal, hedef 0 ile hemen `completed` olur.

**Neden:** "Bu kampanyanın bir kaydı varsa iş yapılmıştır" kontrolü, yazma yarıda kesilirse kalan kişileri sessizce kaybeder. 10.000 müşteride iki kanalın yazılması 256 ms sürdü ([ölçüm](docs/adr/0028-kilit-sirasi.md)); sayfalara bölmek gerekmez.

### D19. Kanal başına tek gönderim zinciri vardır, her turda tek kampanya gider
**Karar:** Her kanalda aynı anda tek bir River gönderim işi çalışır. İş sırası gelen kampanyayı seçer, en fazla 100 kişisini alır, sırasını bekler, izinleri kontrol eder ve tek istekle gönderir. Kabul sonucunu, kampanya sayaçlarını ve sonraki işi aynı transaction'da yazar.

**Bir turun seçimi:**
- Kampanyalar turları sırayla alır. En uzun süredir tur almayan kampanya önce gelir.
- 100 yerin 90'ı ilk gönderimlere, 10'u zamanı gelmiş tekrarlara ayrılır. Bir taraf dolmazsa yerini öbürü kullanır.
- Yalnızca tekrarı kalan kampanyalar, ilk gönderim bekleyen başka kampanya varken 10 turdan en fazla birini alır.

**Neden:**
- Twilio'nun [toplu isteği](https://www.twilio.com/docs/bulk-messaging/api/message-resource) tek içerik alır (D42). Reddin hangi kampanyaya ait olduğu da belli olur.
- Sürekli hata alan kişiler ilk gönderimleri en fazla yaklaşık %11 geciktirir. Tekrarlar da kanal hiç boşalmasa bile yapılır.
- Bir milyon kişilik kampanya, 50 kişilik kampanyayı saatlerce bekletmez.
- Gönderim işleri aynı satır için yarışmaz, kendi sahiplenme kodumuz gerekmez.

**Sayaçlar:** Sayaç, durumu değiştiren transaction'da ve yalnızca gerçekten değişen satır kadar değişir. Kilit sırası D55'tedir.

**Zincirin sonu:** İş önce kendini bitmiş yazar, sonra bekleyen var mı diye bakar. O sırada yeni kişi eklenirse ya bu iş onu görür ya da yeni iş açılır; kişi işsiz kalmaz. 5 saniyede bir çalışan periyodik iş yalnızca yedektir.

**Zinciri uyandırma:** Hazırlama, yeni tekrar açan webhook ve periyodik iş aynı fonksiyonu kullanır. Sonraki tur ileri bir saate kuruluysa öne çekilir; yoksa yeni kampanya, eski bir tekrarın 15 dakikasını beklerdi.

**Donup uyanan worker:** Yerine başka iş başlamışsa mesaj sonuçlarını yazar, ama zincire dokunmaz.

**Bilinen sınırlar:**
- 10'ar kişilik 10 kampanya, 1 yerine yaklaşık 10 saniye sürer.
- Aynı kanalda paralel gönderim yoktur. Provider yaklaşık 1 saniyeden yavaşsa hız düşer; 3 saniyede yaklaşık 33 mesaj/sn (hesap).
- Worker çökerse o kanal, iş kurtarılana kadar çoğunlukla 60-95 saniye durur. Üç worker birden ölürse en geç 2,5 dakikada sürer (en uzun 119,7 saniye ölçüldü, hesaplanan üst sınır yaklaşık 125 saniye).

**Artifact:** [Kampanya akış haritası](https://claude.ai/artifact/7Gr5SEDdSDf6eRnaYsARyW), "Tek bir kişinin gönderim durumu" bölümü.

**Elenen seçenekler:** [ADR 0008](docs/adr/0008-kanal-basina-tek-zincir.md)

### D55. Gönderim sırasında önce kampanya kanalı kilitlenir
**Karar:** Başlatılmış kampanyanın gönderimlerini değiştiren her transaction önce `campaign_channels` satırını kilitler. Satırlar kilit alındıktan sonra, ayrı bir sorguyla okunur; yeni duruma `domain` içindeki saf bir fonksiyon karar verir.

- Bütün tablolar için tek kilit sırası vardır ([spec §6](docs/spec.md)).
- Kanalı ve kampanyayı kapatan kontrolü, kanalı kilitleyen her transaction en sonda yapar.
- Provider ve AI çağrılırken açık transaction yoktur.
- Hazırlık ekranındaki düzenlemeler kilitle değil, `version` ile korunur (D40).
- Gönderimi süren ama takılan kampanyayı arayan onarım işi yazılmaz; açık kanalda her zaman yapılacak iş kaldığı testlerde tek sorguyla kanıtlanır.

**Neden:** Kilit olmadan son iki sonuç aynı anda gelince iki iş de öbürünü sürüyor sanır; denemede 500 kampanyanın 499'u `sending` durumunda kaldı, kilitle hiçbiri kalmadı. Kanal ayrıca iptal edildikten sonra kişi yeniden sıraya dönemez. Onarım işi, kilit hatasını gizlerdi.

**Bilinen sınır:** Aynı kampanya kanalının işleri birbirini bekler. Saniyede 100 sonuç gelirken 100 kişinin yazılması p99 7,3 ms yerine 8,9 ms sürdü.

**Elenen seçenekler:** [ADR 0028](docs/adr/0028-kilit-sirasi.md)

### D20. Kanal başına saniyede en fazla 100 mesaj, worker sayısından bağımsızdır
**Karar:** Bütün worker'lar her kanal için veritabanındaki tek satırdan sıra alır. Sıralar 1,05 saniye aralıklıdır ve bir sırada en fazla 100 mesaj gider. Sırasına 50 ms'den fazla geç kalan worker göndermez, yeni sıra alır. Aktif kampanyalar turları sırayla alır (D19).

**Neden:** Worker sayısını artırmak limiti değiştirmemelidir. Limit, alma (claim) anında değil gönderme anında uygulanır, çünkü provider gönderme hızını ölçer. 1 milyon kişilik kampanya kanalı yaklaşık 3 saat doldurur; küçük kampanya bunu beklememelidir.

Limit küçük bir interface'in arkasındadır; trafik çok artarsa yalnızca bu parça değiştirilir.

**Bilinen sınır:** Ağ gecikmesindeki oynama provider'a varış aralığını değiştirebilir. Provider bu durumda 429 döner ve D21 uygulanır.

**Elenen seçenekler:** [ADR 0009](docs/adr/0009-hiz-limiti-postgreste.md)

### D21. Hatalar sınıflarına göre ele alınır
Hatanın bir kısmı istek yanıtında, kişiye ait olanlar webhook ile sonradan gelir (D43).

| Durum | Davranış | Neden |
|---|---|---|
| SMS: telefona ulaşılamadı | 5, 10 ve 20 saniye arayla 3 tekrar, sonra `failed` | Kısa kopmayı yakalar, kampanya uzamaz. Uzun süre kapalı telefon mesajı almaz |
| Email: gecikti | Biz tekrar etmeyiz, sonuç beklenir | Twilio [72 saate kadar kendisi dener](https://www.twilio.com/docs/email/concepts/deliverability/deferrals); biz de denersek iki email gidebilir |
| Kalıcı adres hatası | Tekrar yok, `failed`; adres D45'e göre kapatılır | Tekrar sonucu değiştirmez |
| STOP | `skipped`, o kanalın izni kapanır | Alıcı mesaj istemiyor |
| Spam şikâyeti | Gönderim `delivered` kalır, o kanalın izni kapanır | Mesaj ulaşmıştır, kişi yenisini istemiyor |
| İçerik reddi | Tekrar yok, `failed`; metin herkeste reddedilirse D44 | Aynı metin yine reddedilir |
| 429 | Kanal en az `Retry-After` kadar durur; provider süre vermediyse 5 saniyeden başlayıp ikiye katlanarak en fazla 60 saniye. Kimsenin hakkı yanmaz | Sorun kişide değil kanalda |
| 503, bağlantı kurulamadı | Kanal 2 saniyeden başlayıp ikiye katlanan, en fazla 60 saniyelik aralıklarla dener (`Retry-After` daha uzunsa o geçerlidir), kimsenin hakkı yanmaz | Kesinti sağlam kişileri `failed` yapmamalı |
| Belirsiz: timeout, 408, 500, 502, 504, çökme | D22 | Gidip gitmediği bilinmiyor |
| Üst üste 3 belirsiz yanıt (devre kesici) | Kanal 10 saniye durur, sonra tek istekle dener. Yine olmazsa süre ikiye katlanır, en fazla 60 saniye | Uzun 500 kesintisi sağlam kişilerin tekrar hakkını bitirmemeli |
| 401, 403 | Kanal durur, dakikada bir denenir, ekranda nedeni yazar | Hata bizde; alıcılar `failed` olmamalı |
| Tüm istek 400, bütün hatalar kişi gösteriyor | O kişiler `failed`, kalanlar yeniden sıraya girer | Bozuk kayıtlar diğerlerini engellemez |
| Tüm istek 400, neden provider'ın hata biçiminde ama kişi belli değil | Kampanyanın o kanalı iptal edilir (D44) | İstek tek kampanyaya aittir, sorun içeriktedir |
| Tüm istek reddedildi, neden tanınmıyor: okunamayan 400, 3xx, diğer 4xx | Kanal durur, dakikada bir denenir, kimsenin hakkı yanmaz | Nedeni bilinmeyen hatada geri alınamaz iptal yapılmaz |
| Batch'teki herkes sonradan tanınmayan hata aldı, kanalda hiç teslim yok | O kişiler `failed`, kanal bir dakika durur | Aynı hatayla binlerce kişi harcanmaz |

**Bekleme hesabı:** Üstel artış (exponential backoff) ve rastgele sapma (jitter) tek pakettedir: `internal/retry`. Sapma beklemenin en fazla %25'i ve 15 saniyedir, yalnızca uzatır; provider'ın istediği süreden önce denenmez. Kanal beklemeleri, kişi tekrarları, River işleri, Postgres'e yazma ve AI'ın tek tekrarı bunu kullanır.

Başlatmadan 24 saat sonra hâlâ gönderilememiş kişi `failed` olur. `Retry-After` saniye ve HTTP tarihi formatlarında okunur. Sınıf yalnızca HTTP koduna değil, provider'ın hata koduna da bakılarak seçilir.

**Elenen seçenekler:** [ADR 0010](docs/adr/0010-retry-ve-belirsiz-sonuc.md)

### D22. Belirsiz sonuç önce provider'a sorulur, bulunamazsa tekrar gönderilir
**Karar:** Yanıtsız kalan istekte sıra şöyledir: önce `deliveries` satırına bakılır, `sending` değilse iş biter. `sending` kaldıysa Valkey'deki kabul kaydına bakılır. Kayıt yoksa provider'a `batch_id` etiketiyle iki kez sorulur. Orada da yoksa izin yeniden kontrol edilir ve kişi yeni bir batch ile, en fazla 2 kez, tekrar gönderilir.

**Sorgu yanıt vermezse** kişi "bulunamadı" sayılmaz. Gönderimden bir saat sonra hâlâ yanıt yoksa `unconfirmed` olur ve tekrar gönderilmez; yoksa kampanya hiç tamamlanmazdı.

**Kabul kaydı:** Provider isteği kabul edince ayrı bir goroutine, batch'in `operationId` değerini Valkey'e yazar. Ana akış bunu beklemez ve aynı anda Postgres'e yazar. Kaydın bulunması kanıttır, bulunmaması "gitmedi" demek değildir.

**Neden:** Nadir durumda çift mesaj, hiç gitmeyen mesajdan iyidir. Sorgu, çift gönderim ihtimalini azaltır.

**Bilinen sınır:** Okunan Twilio dokümanlarında idempotency anahtarı bulunamadı. Provider isteği iki sorgudan da sonra işlerse kişi iki mesaj alabilir.

**Elenen seçenekler:** [ADR 0010](docs/adr/0010-retry-ve-belirsiz-sonuc.md)

### D42. Mock provider Twilio'yu örnek alır
**Karar:** SMS ve email, Twilio'nun toplu gönderim biçimini kullanır: istek başına tek içerik, kişiye özel değişkenler ve etiketler. Yanıt 202 ve `operationId` değeridir; kişilerin sonucu sonradan gelir. Bizim isteğimiz en fazla 100 kişiliktir. Email webhook'u, yine Twilio'nun olan SendGrid'i örnek alır.

**Neden:** Gerçek servisler mesajın telefona ulaştığını istek anında bilmez. Bütün hataları anında dönen bir mock, gerçek hayattaki en zor durumları gizler. İki kanal aynı biçimde çalıştığı için tek istemci yeter.

**Bilinen sınırlar:**
- Twilio'nun toplu SMS API'si [beta](https://www.twilio.com/docs/bulk-messaging) durumundadır. Yalnızca davranışı örnek alınır.
- Kişi etiketinin webhook'ta geri geldiği SendGrid'de yazılıdır, Twilio SMS dokümanında bulunamadı. Mock'ta geri geldiği varsayılır.

**Elenen seçenekler:** [ADR 0017](docs/adr/0017-twilio-ornek-alindi.md)

### D59. Provider sözleşmesi tek biçimdir, mock kendi tiplerini yazar
**Karar:** SMS ve email aynı istek, sorgu ve webhook biçimini kullanır. Alanlar [spec §9](docs/spec.md)'dadır.

- **Ayrı kod:** Mock provider uygulamanın tiplerini kullanmaz. İki taraf elle yazılmış aynı örnek JSON dosyalarına ve sabit bir imza örneğine karşı test edilir.
- **"Bulunamadı"** yalnızca bütün sayfalar okunduktan sonra söylenir. 404 ve diğer hatalar "bulunamadı" değildir.
- **Webhook** olay dizisidir. Bozuk tek olay atlanır ve sayılır, kalanlar işlenir. Yeniden denenen webhook yeni zamanla imzalanır.
- **İsimler** email'e HTML kaçışıyla yazılır; bunu göndermeden önce biz yaparız.
- **Senaryo planı** (D65) yalnızca `/admin` altındadır. `/admin` ayrı porttadır, dışarı açılmaz.
- **Etiketler** `delivery_id`, `batch_id` ve `campaign_id`'dir. Sonuncusu, senaryo koşusunun kendi kampanyasının kabullerini provider'dan okuyabilmesi içindir.
- **Mock'un durumu** bellektedir. Yeniden başlayınca, tanımadığı eski batch için "yok" demez, 503 döner.

**Neden:** Ortak tip, sözleşme hatasını iki tarafta birden gizler. Yanlış bir "bulunamadı" kişiye ikinci mesajı yollatır. Provider ismi HTML'e olduğu gibi koyar; kaçış yapılmazsa isim alanı email'e link ekleyebilir.

**Bilinen sınır:** Mock yeniden başlayınca bekleyen webhook'ları kaybolur; o kişiler süresi dolunca `unconfirmed` olur.

**Elenen seçenekler:** [ADR 0032](docs/adr/0032-provider-sozlesmesi.md)

### D43. Sonuç webhook ile gelir, gelmezse kontrol işi sorar
**Karar:** Kabul edilen gönderim `provider_sent` olur. `api` webhook'un imzasını doğrular, olayı ve onu işleyecek River işini aynı transaction'da yazar, 200 döner. `worker` olayları toplu işler. Olay kimliği unique'tir.

**Kontrol işi:** Dakikada bir, uzun süredir `provider_sent` kalanları provider'a sorar. SMS'te 1 saat, email'de 72 saat sonuç gelmezse gönderim `unconfirmed` olur ve tekrar gönderilmez.

**Sıra karışırsa:** `delivered`, hangi denemeden gelirse gelsin geçerlidir. Hata yalnızca kişinin son denemesine aitse işlenir. Kesin sonuç geri alınmaz. `unconfirmed` sonradan `delivered` veya `failed` olabilir, ama yeni tekrar başlatmaz.

**Neden:** Twilio webhook'larda [sıra garantisi vermez](https://www.twilio.com/docs/messaging/guides/track-outbound-message-status) ve sunucumuz 500 dönerse [varsayılan olarak yeniden denemez](https://www.twilio.com/docs/usage/webhooks/webhooks-connection-overrides). Yalnızca webhook'a güvenmek kişileri sonsuza kadar "bekliyor" bırakır.

**Elenen seçenekler:** [ADR 0017](docs/adr/0017-twilio-ornek-alindi.md)

### D44. Kampanyanın bir kanalı iptal edilebilir
**Pazarlamacı:** Süren gönderimde **İptal et** düğmesiyle. İptal geri alınamaz; duraklatma ve devam ettirme yoktur.

**Sistem**, iki durumda kendisi iptal eder:
- Kanalda henüz hiç teslim yokken bir batch'in tamamı içerik nedeniyle (örneğin spam filtresi) reddedilirse.
- Provider isteğin tamamını kendi hata biçimiyle reddeder ve hatalardan en az biri kişi göstermezse.

Nedeni tanınmayan toplu hatada iptal etmez; kanal durur ve dakikada bir denenir (D21).

**Sonra:** Bekleyenler `skipped` olur, yoldaki mesajların sonucu işlenir. Diğer kanal ve diğer kampanyalar sürer. Ekran iptal nedenini gösterir.

**Tamamlanma:** Gönderilecek ve tekrar denenebilecek kimse kalmayınca kanal `completed` olur. SMS sonuçları beklenir, çünkü tekrar gerektirebilir. Email sonuçları beklenmez, çünkü email'i biz tekrar etmeyiz. İptal edilen kanalda tekrar açılmadığı için hiçbir kanalın sonucu beklenmez. İki kanal da kapanınca kampanya `completed` olur. Sonradan gelen sonuçlar sayıları günceller.

**Tekrar beklerken:** Herkes bir kez denendiyse ekran "Gönderiliyor" yerine "Ana gönderim bitti, hata alanlar tekrar denenecek" yazar. Tekrarlar arka planda sürer, başka kişiyi veya kampanyayı bekletmez ve iptal edilebilir. Birkaç kişinin tekrarı ana gönderimi sürüyormuş gibi göstermemelidir. Elenen seçenekler: [ADR 0010](docs/adr/0010-retry-ve-belirsiz-sonuc.md).

**Neden:** Reddedilen metni binlerce kişiye daha denemek boşunadır. Tek ve kesin bir karar, yarım kalmış gönderim, karar süresi ve unutulan kampanya sorunlarını hiç doğurmaz. İptal geri alınamadığı için, metni daha önce birine ulaşmış kampanyayı sistem metin reddi yüzünden iptal etmez; son turda tek kalan kişinin reddi bütün kanalı kapatmamalıdır.

**Bilinen sınır:** Ret sonradan geldiği için iptalden önce birkaç tur daha gidebilir. Provider'a verilmiş mesaj geri alınamaz. Teslimler başladıktan sonra gelen metin retlerinde kararı pazarlamacı verir.

**Elenen seçenekler:** [ADR 0010](docs/adr/0010-retry-ve-belirsiz-sonuc.md)

### D45. Kalıcı hata veren adres kapatılır
**Karar:** Adres kanal bazında kapatılır; neden, provider kodu, kampanya ve tarih saklanır. Kapalı adres kitleye girmez.

| Neden | Ne zaman kapanır |
|---|---|
| Sabit hat, geçersiz biçim, var olmayan email | Hemen |
| Numara bilinmiyor ([30005](https://www.twilio.com/docs/api/errors/30005)) | İki ayrı kampanyada olursa |
| Telefon kapalı, posta kutusu dolu, içerik reddi, bizim hatalarımız | Hiçbir zaman |

**Ekranda:** Hedef sayının altında kapalı kişi sayısı nedenleriyle görünür. Kişi listesi gösterilmez.

**Yeniden deneme:** Kampanyadaki "Kapalı adresleri de dene" anahtarı bu kişileri kitleye ekler. Varsayılan kapalıdır ve yalnızca başlatmadan önce değişir. Teslim edilirse adres açılır, hata alırsa kapalı kalır. Adres değişirse kapatma geçersiz olur. İzni kapalı kişi hiçbir zaman eklenmez.

**Neden:** Ulaşılamayan adrese her kampanyada yeniden yollamak boşa gönderimdir ve gerçek hayatta gönderenin itibarını düşürür. Twilio 30005 için yeniden deneyip doğrulamayı önerir.

**Ölçüm:** 10.000 müşteride kapalı adres kontrolü kitle sayımını 9 ms'den 29 ms'ye çıkarır (p50). Sayım yalnızca kitle değişince yapılır, bu yüzden kabul edildi.

### D41. Yardımcı bellek Valkey'dir
**Karar:** Canlı AI metni (D27) ve provider'ın kabul kaydı (D22) Valkey'de durur. Diske saniyede bir yazılır (AOF `everysec`). Gerçek kayıt her zaman Postgres'tedir.

**Neden:** Redis protokolüyle uyumludur, BSD lisanslıdır ve varsayılan Docker ayarlarıyla çalışır. `docker compose up` her bilgisayarda ek ayar istememelidir.

**Bilinen sınır:** Elektrik kesintisinde son yaklaşık 1 saniyenin kaydı [kaybolabilir](https://valkey.io/topics/persistence/). Bu durumda provider'a sorulur.

**Elenen seçenekler:** [ADR 0016](docs/adr/0016-valkey-secildi.md)

## Güvenlik

### D23. Login yoktur, anonim kimlik vardır
**Karar:** Sunucu tahmin edilemeyen rastgele bir kimlik üretir ve `HttpOnly` cookie olarak verir. İmza yoktur; kimliği bilmeyen onu üretemez. Kampanyayı yalnızca oluşturan kimlik görür. AI çağrısı başlatabilen isteklerin limiti kimliğe ve IP'ye göredir. Tüm sistem için günlük AI harcama tavanı vardır.

**Neden:** Case login istemiyor. Tarayıcının ürettiği ID değiştirilebilir. Cookie de silinebildiği için asıl maliyet koruması IP limiti ve harcama tavanıdır.

## Teslim

### D24. Teslim edilecekler
`docker compose up` (seed ve mock provider dahil), `make test`, `README.md`, `DECISIONS.md`, `CLAUDE.md` ve `ai-sessions/`. Oturumlar Claude Code'un ham JSONL kayıtlarıdır; yalnızca kişisel email, kullanıcı adı ve jeton maskelenir.

### D25. Seed 10.000 müşteri ve hazır kitleler içerir
**Karar:** Sabit rastgelelik anahtarıyla her kurulumda aynı müşteriler oluşur. Tarihler kurulum anına göre hesaplanır. Davranış verisi, katalogdaki değerleri kullanan örnek prompt'ların şu büyüklükte kitleler seçeceği şekilde üretilir:

| Örnek prompt'un seçtiği | Mesaj |
|---|---|
| Case'teki İstanbul örneği, SMS ve email toplamı | 1.000 |
| SMS isteyen kampanya | 3.000 |
| Email isteyen kampanya | 5.000 |
| İki kanalı isteyen kampanya | 3.000 SMS ve 5.000 email |
| Kimsenin uymadığı kural | 0 |
| Desteklenmeyen koşul ve prompt injection | uyarı veya ret |

Kanalı seed değil prompt belirler. İzinleri rastgele değiştiren worker değişikliği 2 dakika sonra geri alır ve ayarla kapatılabilir.

**Neden:** Rate limit, retry ve canlı takip ancak binlerce mesajlık gönderimlerde gözlemlenebilir. Sabit tarihler "son 30 gün" kurallarını zamanla boşa düşürür. İzin worker'ı açıkken kesin sayı bekleyen testler çalışamaz. Değişiklikler geri alınmazsa izin oranı saatler içinde %50'ye kayar ve hazır kitleler bozulur. Arada STOP diyen kişinin izni geri açılmaz (D56).

## Canlı takip

### D26. Ekrana akış SSE ile yapılır
**Karar:** AI metni ve gönderim durumu SSE ile gider. Başlatma ve talimatlar normal HTTP isteğidir. Ekran yeniden bağlanınca gönderim durumunu veritabanından, süren AI metnini Valkey'den kaldığı yerden alır. İzlenen kampanyanın sayılarını `api` saniyede bir veritabanından okur.

**Neden:** Akış yalnızca sunucudan ekranadır. SSE, Fiber v3 içinde yerleşiktir ve tarayıcı kopunca kendisi yeniden bağlanır.

**Bilinen sınır:** HTTP/2 yoksa tarayıcı, domain başına tüm sekmelerde toplam 6 bağlantı açar (D52).

**Elenen seçenekler:** [ADR 0011](docs/adr/0011-canli-ekran-sse.md)

### D27. AI üretimi River işidir, canlı metin Valkey'den akar
**Karar:** AI'ı `worker` çağırır. Üretim satırı, kampanya kilidi ve River işi aynı transaction'da yazılır. `worker` gelen metni bir Valkey Stream'ine, tamamlanan ham yanıtı doğrulamadan önce Postgres'e yazar. `api` yalnızca Valkey'den okuyup ekrana iletir.

**Neden:** Sekme kapansa veya `api` çökse de üretim sürer; pazarlamacı döndüğünde sonucu hazır bulur. Parası ödenmiş yanıt kaybolmaz.

**Çökmeden sonra sıra:** Postgres'te ham yanıt varsa oradan, yoksa Valkey'de tamamlanmış yanıt varsa oradan devam edilir. İkisi de yoksa AI otomatik olarak en fazla bir kez daha çağrılır.

**Yarıda kalmış sayma:** Son çağrı başlayalı 2,5 dakika geçmeden üretim "yarıda kaldı" diye bitirilmez. River, bağlantısı kopan worker'ın geç yazdığı sonucu işin yeni denemesine işleyebilir; iş bitmiş veya hatalı görünürken AI çağrısı sürüyor olabilir. Bedeli: ikinci çağrısı da gerçekten çöken üretimin bittiği en çok 2,5-3,5 dakika sonra anlaşılır.

**Tekrar dene:** Başarısız üretimi aynı satırla yeniden kuyruğa koyar. Yanıt kayıtlıysa ve sorun yanıtta değilse AI çağrılmaz (düzeltme çağrısı kullanıldıysa yanıt her durumda silinir, çünkü kayıttaki bozuk ilk yanıt olabilir). Çalıştırma numarası hiç sıfırlanmaz; önceki denemenin Valkey'deki yanıtı yeni denemede kullanılmaz.

**Valkey kapalıysa:** Üretim durmaz. Canlı metin görünmez, sonuç bitince Postgres'ten gelir.

**Bilinen sınır:** `worker`, AI yazarken çökerse yarım yanıt kullanılamaz ve ikinci çağrının parası ödenir. Geç yazılan hata çağrıdan önceki bir kopmadan gelirse iki çağrı aynı anda sürer; toplam yine ikiyi aşmaz. Claude'un kopan akışına [yeniden bağlanma yolu bulunamadı](https://platform.claude.com/docs/en/build-with-claude/streaming).

**Elenen seçenekler:** [ADR 0015](docs/adr/0015-ai-uretimi-river-valkey.md)

## Arayüz

### D46. Pazarlamacının arayüzü iki sayfadır
**Karar:** `/` istek kutusunu, örnek istekleri ve geçmiş kampanyaları gösterir. `/campaigns/$id` kampanyanın durumuna göre hazırlık veya canlı takip görünümünü açar; başlatma onayı bu sayfada bir penceredir. Senaryo modunun ayrı sayfası `/scenario` adresindedir ve pazarlamacının adımlarında yer almaz (D67). Her işlem telefonda da çalışır, ama tasarım masaüstü önceliklidir. Telefonda takip ve **İptal et** ayrıca tasarlanır.

**Kampanyanın adı yoktur.** Listede isteğin başı, oluşturma tarihi ve saati, kanallar ve durum görünür; alıcıları hazırlanmış kampanyada kanal başına hedef de yazar. Elenen seçenekler: [ADR 0021](docs/adr/0021-kampanya-adi-yoktur.md)

**Neden:** Tek adres, sayfa yenilenince kampanyanın güncel halini açar. Dashboard'da gösterilecek toplu veri yoktur. Sohbet ekranı, kitle, SMS ve email'in ayrı talimat kutularına (D8) uymaz. Telefonda acil olan iş, süren gönderime müdahaledir.

### D47. Arayüz hazır template üzerine kurulmaz
**Karar:** Boş bir Vite projesine shadcn'in yalnızca gereken bileşenleri eklenir. Template'ler kod düzeni ve görsel kalite için referanstır, kodları kopyalanmaz.

**Neden:** Uygun template'ler 10-30 sayfalık admin panelleridir, bizde iki sayfa vardır. Kodun çoğu silinir ve seçmediğimiz kütüphaneler devralınırdı.

**Elenen seçenekler:** [ADR 0018](docs/adr/0018-hazir-template-kullanilmaz.md)

### D48. Hazırlık ekranı üretim bitene kadar bekler
**Karar:**
- **`generating` yalnızca ilk kural çağrısıdır.** Kural geçerliyse kampanya `ready` olur. İçerik hatası bütün sayfada değil, yalnızca metin kartlarında görünür.
- **Anahtarlar AI çağrısı başlatmaz.** Kanal veya kapalı adres anahtarı metni eksik bırakırsa kart **Metni üret** düğmesi gösterir. Düğme bütün eksik metinleri tek çağrıda üretir. Kapatılan kanalın metni saklanır.
- **Üretim sürerken** diğer kartlara yazılabilir, ama kaydetme, talimat, anahtarlar ve başlatma bitene kadar kapalıdır. Beklerken basılan işlem sıraya alınmaz.
- **Elle düzenleme** Kaydet ve Vazgeç ile yapılır. Kaydedilmemiş değişiklik varken başlatma ve o kartın talimatı kapalıdır; sayfadan çıkmak onay ister.
- **409 gelince** yazılan metin silinmez. Başlatma hiçbir zaman otomatik tekrarlanmaz.
- **Başlat** ve **İptal et** onay penceresi ister.

**Neden:** Hazır kitle, içerik hatası yüzünden kaybolmamalıdır. Bir anahtar habersiz para harcamamalıdır. Sıraya alınan işlem, AI'ın yeni metni görülmeden onu silebilir veya binlerce kişiye gönderebilirdi. Otomatik kayıt, üretimle ve `version` ile sürekli çakışırdı.

**Ayrıntı:** [Ekranların durumları ve akışı](docs/wayfinder/frontend/issues/01-ekran-durumlari.md)

### D49. Görsel yön "Sayım"dır, yalnızca açık tema vardır
**Karar:**
- **Ana fikir:** Kitledeki her kişinin hesabı verilir. Kitle kartındaki hedef sayı, gönderimde durumlara göre dolan çubuğa dönüşür. Durum sayılarının toplamı her an hedefe eşittir. Çubuk tek başına kullanılmaz, yanında işaretli liste durur.
- **Durumlar renksiz de ayrılır:** Her durumun kendi şekli, dolgu deseni ve yazısı vardır. İptal kişinin değil kanalın durumudur; sayı olarak değil, kanalın üstünde şerit olarak görünür.
- **Her rengin tek anlamı vardır:** Petrol teslim, çizgili petrol sonuç bekleyen, kırmızı başarısızlık ve form hatası, hardal doğrulanamayandır. Düğmeler koyu yazı rengindedir. Kanalların kendi rengi yoktur.
- **"Sonuç bekleniyor"** sayısı kabul edilenleri (`provider_sent`), yoldakileri (`sending`) ve belirsizleri (`unknown`) birlikte gösterir.
- **Tema:** Yalnızca açık. Renkler anlamlarıyla adlandırılır, koyu tema sonradan ekran kodu değişmeden eklenebilir.
- **Yazı tipi:** Geologica. `@fontsource-variable/geologica` paketiyle uygulamanın içinden yüklenir.
- **Hareket:** Yalnızca bir değişikliği anlatır. AI yazarken görünen efektler de böyledir (D50); hareketi azaltmayı seçen kullanıcıda kapanır. Rakamlar sayarak artmaz, sayfa açılışında animasyon yoktur.

**Neden:** Gönderim binlerce kişiye gider ve geri alınamaz; pazarlamacı kimin ne olduğunu eksiksiz görmelidir. "Kabul edildi" müşterinin kabulü, "gönderildi" ise ulaştı sanılır. Yoldaki kişi "gönderilecek" sayılsaydı **İptal et** penceresi, mesajı alabilecek kişiler için "gönderilmeyecek" derdi. Tek tema, her durumun iki kez denetlenmesini önler.

**Bilinen sınır:** Çubukta çok küçük parçalar zor görünür. Doğru sayı listeden okunur. Belirsiz kişi provider'da bulunamazsa yeniden sıraya girer ve "Sonuç bekleniyor" sayısı azalır.

**Ayrıntı:** [Görsel yön ve tema](docs/wayfinder/frontend/issues/02-gorsel-yon.md)

**Artifact:** [Görsel yön karşılaştırması](https://claude.ai/artifact/KSqKyjkYa6rvutoCVKRcJK). Üç yönü aynı örnek gönderimle yan yana gösterir: Sayım (seçilen), İki hat ve Mesajın kendisi.

**Elenen seçenekler:** [ADR 0019](docs/adr/0019-gorsel-yon-sayim.md)

### D50. Hazırlık tek ekrandadır, metin yazıldığı yerde düzeltilir
**Karar:**
- **Tek ekran:** Kitle, SMS ve email kartları yan yana durur ve sırayla dolar: önce kitle, sonra SMS, sonra email. Pazarlamacı aynı kartta okur, düzeltir, kanalı açıp kapatır ve aynı ekrandan başlatır. Ayrı kontrol adımı yoktur.
- **Yazılma görünümü:** Gelen metin birkaç harflik adımlarla dökülür, her yeni kelime yumuşakça belirir, sonunda imleç yanıp söner. Yazılan kart çerçeveyle öne çıkar, sırası gelmeyen kart soluk durur, beklenen işin yazısından ışık geçer. Gelmemiş metin gösterilmez.
- **Yazım bitince yerleşim oynamaz:** Düğmelerin yeri yazım sürerken de ayrılmıştır, email kutusu kaydırıldığı yerde kalır. Dar ekranda sayfa yazıyı izler, pazarlamacı kaydırınca bırakır.
- **Kart düğmeleri:** Metnin altında **Düzenleme iste** ve **Elle düzelt** durur; kitle kartında yalnızca **Düzenleme iste** vardır. Talimat kutusu basınca açılır, kapatılınca yazılan kaybolmaz. Düzenleme beklenirken eski metin soluk görünür, hata olursa eski haliyle kalır.
- **Kitle kartı:** Kapalı adresler tek satırdır, dökümü ve anahtarı tıklayınca açılır. Uzun istek kısaltılır, düğmeyle tamamı görünür.
- **Kaydırma:** Masaüstünde sayfa kaymaz, uzun içerik kendi kartında kayar. Küçük pencerede ve telefonda sayfa kayabilir.
- **Başlatma:** Alt çubuk kişi sayılarını ve başlatmaya engel olan ilk nedeni gösterir; nedene basınca ilgili kart öne gelir. Onay penceresi sayıları, uyarıları, mesajın geri alınamayacağını ve gönderimin iptal edilebileceğini yazar.

**Neden:** Üç adım, yazılırken okunan içeriği yeniden gösterip yeniden onaylatıyordu; düzenleme de iki ayrı yerde yapılabiliyordu. Adımlara özel üç şey (kapalı adresler, kanal anahtarları, uyarılar) kartlara ve onay penceresine sığar. Onay penceresi kalır, çünkü giden mesaj geri alınamaz.

**Bilinen sınır:** Uyarıların toplu listesi yalnızca onay penceresindedir.

**Artifact:** [Hazırlık ekranı taslakları](https://claude.ai/artifact/DWNYxjddKg6VxA4eaAWh1S). Masa, Odak, Belge ve önce seçilen **Adım** yerleşimini gösterir. Bugünkü ekran, Adım taslağının canlı yazım görünümünden doğdu.

**Elenen seçenekler:** [ADR 0023](docs/adr/0023-hazirlik-yerlesimi.md)

### D51. Takip ekranında her kanalın kendi kartı vardır
**Karar:**
- **Kart:** SMS ve email yan yana iki karttır; telefonda SMS üstte, email altta durur. Kartta sırayla kanalın durumu ve **İptal et**, varsa iptal nedeni veya bekleme notu, çubuk ve yedi durumun listesi bulunur.
- **Kanal satırı:** Kartlar alt altayken üstte iki kanalın adı ve durumu yan yana durur, kaydırınca da görünür kalır. İptal edilen kanal "İptal edildi" yazar. Dokununca ekran o kanalın kartına iner.
- **Liste:** Sayısı 0 olan durum da soluk olarak görünür. Atlanan, başarısız ve doğrulanamayan sayılarının nedenleri kendi satırının altındadır.
- **Onay penceresi:** **İptal et**, kaç kişiye gönderilmeyeceğini ve geri alınamayacağını yazar. Odak **Vazgeç** düğmesinde başlar.
- **Metinler ve kural:** **Giden metinler ve kural** bağlantısıyla salt okunur pencerede açılır.
- **Bağlantı koparsa** son sayılar saatleriyle kalır ve gönderimin bu ekrandan bağımsız sürdüğü yazılır.

**Neden:** Kanallar ayrı iptal edilir ve ayrı biter (D14, D44). Kararı verirken gereken sayılar aynı kartta olur. Kanal satırı olmasaydı telefonda SMS sürerken iptal edilen email, kaydırılmadan görülmezdi.

**Artifact:** [Canlı takip taslakları](https://claude.ai/artifact/AQGG2a9Z5Pzn7Jh3ASUyjX). Hatlar (seçilen), Tablo ve Sonuçlar yerleşimlerini aynı kampanyanın farklı durumlarında gösterir. **Durdur** düğmesi taslaktan sonra tek **İptal et** oldu (D44).

**Elenen seçenekler:** [ADR 0024](docs/adr/0024-takip-yerlesimi.md)

### D52. Canlı veri tek bağlantıdan gelir, bağlantı her açılışta kendine yeter
**Karar:**
- **Açılış:** Her bağlantı önce kampanyanın tam durumunu, sonra AI yazıyorsa taslağı yollar. Ekran kaldığı yeri bildirirse yalnızca eksik parçalar, bildirmezse taslağın tamamı gelir. Önceden yazılmış metin harf harf oynatılmaz, hemen görünür.
- **Değişiklikler:** Durum, metin, kanal veya sayı değişince tam durum yeniden gelir. Başka sekmenin veya sistemin yaptığı değişiklik de böyle görünür. Yazılmakta olan metin silinmez.
- **Ekranda tek yer:** Kampanyanın durumu ve sayıları TanStack Query cache'indedir. Akan taslak yalnızca hazırlık ekranının kendi state'indedir ve kesin metin gelince silinir. Bağlantı açıkken cache'e bağlantı yazar; Query kendiliğinden yeniden çekmez, yoldaki eski istek yazmadan önce iptal edilir. Ekrandakinden önce okunmuş durum (`server_time`) atılır; yoksa **İptal et**'ten hemen sonra gelen eski durum kanalı yeniden sürüyor gösterir.
- **Kopma:** Tarayıcı denemeyi bıraktıysa ekran 1, 2, 4, 8 ve en fazla 15 saniye arayla, rastgele sapmayla yeni bağlantı açar. 3 saniye sonra şerit çıkar. Üç başarısız denemeden sonra durum ayrıca 5 saniyede bir API'den alınır. API 404 dönerse deneme biter.
- **Susan bağlantı:** Sunucu 15 saniyede bir sinyal yollar. 35 saniye hiçbir şey gelmezse bağlantı yenilenir.
- **Sekmeler:** Gizli sekme 10 saniye sonra bağlantısını kapatır, görününce açar. Sonucu kesinleşmiş kampanyada bağlantı açık tutulmaz.
- **AI yeniden çağrılırsa** yarım metin silinir ve "Yazım yarıda kaldı, baştan yazılıyor" yazar. Bunu ekranın bağlantısı değil, sunucunun olayı bildirir. Ekran o sırada kopuksa dönünce süren yazımı, bittiyse son hali alır.
- **Ekran okuyucu:** Akan metin ve sayılar duyurulmaz. Yalnızca dönüm noktaları ve kullanıcıyı bekleten durumlar duyurulur: bağlantının kopması, onay beklenmesi, metnin yazılmaya başlaması ve hazır olması, kanalın iptal edilmesi, kampanyanın tamamlanması. İstek reddedilince veya kampanya hazırlanamayınca odak yeni ekranın başlığına geçer.

**Neden:** Sayfa yenilenince tarayıcı kaldığı yeri bildirmez, yeniden bağlanırken gelen tek bir 502 denemeyi bitirir ve geç gelen API yanıtı yeni veriyi ezer ([ölçümler](docs/wayfinder/frontend/issues/04-sse-arastirmasi.md)). Yeniden bağlanmak AI'ı hiçbir zaman çağırmaz.

**Bilinen sınır:** Aynı anda görünen altı pencere bütün istekleri bekletir. Süreler başlangıç değeridir, ölçülmedi.

**Elenen seçenekler:** [ADR 0025](docs/adr/0025-canli-veri.md)

### D60. API sözleşmesi spec'tedir, iki taraf aynı örnekleri okur
**Karar:** API'nin tek kaynağı [spec §8](docs/spec.md)'dir, OpenAPI yazılmaz. Yanıt örneklerini Go testi, istek örneklerini ekranın testi ekranın yolladıklarıyla karşılaştırır; öteki taraf aynı dosyaları okur.

- **Yanıt:** Kampanyayı değiştiren her başarılı istek 200 ve tam durumu döner.
- **Bağlantı:** Postgres'e yeni bağlantı en fazla 5 saniye bekler. pgx'in kendi sınırı yoktur; takılan tek bir bağlantı isteği veya AI işini süresiz bekletiyordu (testlerde görüldü).
- **Akış:** Postgres 10 saniye okunamazsa `api` akışı kapatır; ekran kopuk olduğunu gösterir. Okumayan istemci 10 saniyede kapanır. Kimlik başına en fazla 20 akış açılır.
- **Limit:** İstek limiti yalnızca AI çağrısı başlatabilen isteklere uygulanır.
- **Kimlik:** Cookie'yi `GET /api/meta` ve kampanya oluşturma verir. `Origin`, isteğin `Host` değeriyle karşılaştırılır.

**Neden:** Backend bilinmeyen alanı reddeder; istekteki bir yazım farkı düğmeyi tamamen bozardı. Yalnızca `ping` yollayan bir akış, veritabanı kapalıyken eski sayıları canlı gösterirdi.

**Elenen seçenekler:** [ADR 0033](docs/adr/0033-http-api-sozlesmesi.md)

### D53. Arayüz az kütüphane kullanır
**Karar:**
- **Framework:** React ve TypeScript, Vite ile. Yönlendirme TanStack Router, sunucu verisi TanStack Query.
- **Bileşenler:** shadcn, Base UI tabanıyla. İkonlar `lucide-react`.
- **Dış shadcn kayıtları** (affectUI, beUI, OrbUI gibi) paket olarak bağlanmaz. Tek bir parça şu şartlarla kopyalanabilir: shadcn'de karşılığı yoktur, MIT lisanslıdır, yeni paket getirmez, renkleri bizim temamızdan alır ve azaltılmış hareketi destekler. Kopyalamadan önce kodu okunur.
- **Formlar:** React'in kendi state'i. Elle düzeltme, yazılan metni ve başladığı metni tutar; çakışma metinler karşılaştırılarak bulunur.
- **API yanıtları:** Zod şemalarından geçer, tipler şemadan çıkar. API yanıtı ve SSE olayı aynı şemayı kullanır. Uymayan yanıtta son doğru veri kalır ve hata görünür. Backend gelince Go testinin ürettiği örnek yanıtlar aynı şemayla denetlenir.
- **Sahte API:** MSW, yalnızca geliştirme ve testte. `docker compose up` çıktısına girmez.
- **Test:** Vitest, jsdom ve Testing Library. `make test` içinde, `node` container'ında çalışır. Playwright ve gerçek tarayıcı kullanılmaz. Kaldığı yerden devam Go testiyle sınanır (D62).
- **Eklenmeyenler:** Grafik, hareket, form ve state kütüphanesi.

**Neden React:** Case sayfası Vue.js yazar, başvuru e-postası seçimi serbest bırakır. Kullandığımız shadcn ve Base UI, React bileşenleridir; ekranlar bunların üzerine kuruldu.

**Neden az kütüphane:** İki sayfa ve üç küçük form vardır. Çubuk düz HTML, hareketler CSS'tir. TypeScript tipi çalışırken denetlemez; adı değişen bir alan ekranda sessizce 0 görünebilirdi.

**Bilinen sınır:** jsdom sayfayı çizmez. Taşma, ekrana sığma, kaydırma, yazı tipi ve azaltılmış hareket otomatik sınanmaz; ekran değişince gözle kontrol edilir. jsdom'da `EventSource` yoktur, testte `eventsource` paketi kullanılır.

**Elenen seçenekler:** [ADR 0026](docs/adr/0026-arayuz-kutuphaneleri.md)

## Test

### D28. Testler mock LLM, eval gerçek Claude kullanır
**Karar:** `make test` API key istemez. `make eval` yaklaşık 40 Türkçe örneği gerçek Claude'a yollar. Kural örneklerinde seçilen müşteriler karşılaştırılır. İçerikte limit, indirim oranı ve yasak değişken; ayrıca prompt injection örnekleri kontrol edilir. Eşikler: güvenlik %100, kural doğruluğu en az %90.

**Neden:** Testler ücretsiz ve tekrarlanabilir olmalıdır. Aynı kitle farklı JSON'larla yazılabildiği için metin karşılaştırması yanlış hata verirdi.

**Test ortamı:** `make test` gerçek Postgres ve Valkey'i geçici container'da açar, yalnızca Docker ister (D62). Testler bitince container, ağ ve volume'lar silinir; test süreci çökse bile temizlik ayrı bir yardımcı container (Ryuk) tarafından yapılır.

**Kanıtlanacak durumlar:**
- Worker gönderim ortasında ölünce kimse kaybolmaz; provider sorgusu çalışırken kimse iki mesaj almaz.
- 5 worker birlikte çalışırken kanal saniyede 100 mesajı aşmaz.
- `Retry-After` iki formatta da uygulanır.
- İzni gönderimden önce kapanan kişiye mesaj gitmez.
- Webhook iki kez, sırasız veya hiç gelmese de sonuç ve sayaçlar doğru kalır.
- Sürekli hata alan 50 kişi, diğerlerinin gönderimini durdurmaz.
- Hazırlama işi iki kez çalışınca kampanya iki kez başlamaz.
- `api` veya `worker` AI üretimi sırasında ölünce sonuç kaybolmaz; AI en fazla iki kez çağrılır.

**Neden gerçek servisler:** Bu hataların çoğu sahte veritabanında görünmez.

## Platform

### D31. Servisler
**Karar:** `web`, `api`, `worker`, `mock-provider`, `postgres`, `valkey`, `otel-lgtm`; senaryo modu için `runner` ve `gate` (D64). `api` ve `worker` aynı Go kodundan iki ayrı süreçtir.

**Neden:** Uzun süren işler HTTP isteklerini etkilemez ve worker sayısı ayrı artırılabilir. AI üretimi ile gönderim ayrı River kuyruklarındadır, biri diğerini bekletmez.

### D38. Kod tek projedir, clean architecture kullanır
**Karar:** Dört katman vardır: `domain`, `application`, `infrastructure`, `presentation`. Bağımlılık içe doğrudur; somut servisleri interface'lere yalnızca `cmd` bağlar. Use case'ler `composer`, `campaign` ve `delivery` paketlerindedir, `domain` tek pakettir. `api`, `worker` ve `mock-provider` ayrı programlardır.

- Interface'i kullanan use case paketi tanımlar; tablo başına repository yazılmaz.
- **Tek adımda kaydedilen değişiklik** tek metotla kaydedilir; use case transaction görmez.
- **Birçok nesneyi değiştiren `delivery` akışları** `store.Transact(ctx, func(tx Tx) error)` kullanır. Adımların sırası use case'tedir. Gövde, dıştaki store'u ve provider'ı göremeyen bir paket fonksiyonudur. Transaction, kilit sırasını (D55) bozan adımı ve eksik kapanış kontrolünü çalışırken reddeder.
- Transaction'ı `infrastructure/postgres` pgx ile yazar, ORM kullanılmaz.
- Use case "fiil + nesne" adlı bir metottur ve kendi dosyasındadır. SQL dosyaları tabloya göre adlandırılır.
- API yanıtları kendi tiplerini kullanır. JSONB kolonlarının biçimi `domain` tiplerinin etiketlerindedir ve bir testle sabitlenir.
- Bağımlılık yönünü `make test` içindeki bir Go testi denetler.
- Go projesi `go.mod` ile birlikte `backend/`, arayüz `web/` altındadır. `make` ve `docker compose` kökten çalışır.
- Modular monolith yapılmaz. Design pattern yalnızca somut bir sorunu çözüyorsa kullanılır.

**Neden:** Webhook işleme tek transaction'da gönderime, sayaca, izne, kapalı adrese ve kampanyaya yazar; alanlara bölünmüş bir düzen bunu böler. Bu akışların kararları `postgres` içinde kalınca okuyan, uygulamanın ne yaptığını use case'te göremiyordu; adımlar bu yüzden `application`'a taşındı.

**Kod düzeni:** [docs/design/backend.md](docs/design/backend.md)

**Elenen seçenekler:** [ADR 0012](docs/adr/0012-modular-monolith.md)

### D62. Testler yalnızca Docker ister, yarış ve çökme gerçekten üretilir
**Karar:** Go testleri sabit sürümlü `golang` container'ında `-race` ile koşar. Test container'ı Docker soketiyle Postgres ve Valkey açar.

- **Taklit:** Postgres, Valkey ve River hiçbir testte taklit edilmez. Taklit edilebilenler AI, saat ve provider'dır; provider için entegrasyondan itibaren gerçek mock provider kullanılır.
- **Ayrılık:** Her test, hazır bir şablon veritabanının kopyasını alır ve paralel koşar.
- **Yarış:** Test satırı kilitler, iki işin de beklediğini Postgres'ten doğrular, sonra kilidi bırakır. Sabit süre beklemek yasaktır.
- **Çökme:** Öldürme anını satır kilidi veya provider senaryosu belirler, koda test noktası konmaz. Süreç gerçekten öldürülür.
- **Paralellik:** Aynı anda en fazla 24 test koşar (24 çekirdekte ölçüldü; daha küçük bilgisayarda `PARALLEL=12`). Gönderim gerçek saniyelik sıralar kullanır; fazlası bilgisayarı yavaşlatıp sıra kaçırtır. Kesin sıra bekleyen testler kaçan sıraları hesaba katar.
- **Süreler** testte kısaltılır. Gerçek ayarla çökme `make test-e2e` içinde, ekranla aynı yoldan çalıştırılan üç senaryo koşusuyla sınanır: kesintide ölen `worker`, 30 saniyelik `api` ölümü, bozuk AI yanıtı. ✗ da "denenmedi" de testi düşürür. Uçtan uca testler dört gruba ayrılır ve her grup kendi Compose projesinde, aynı anda koşar. Adı hiçbir grupta geçmeyen test son grupta koşar, unutulamaz.
- **Hız sınanmaz:** Test ne olduğunu sınar, ne kadar hızlı olduğunu değil; yoksa sağlam kod yavaş bilgisayarda kalır. Ölçülen süre yalnızca loglanır. Süre, bozuk davranışı ayırt eden tek işaretse bol payla sınanır (örneğin boştaki `worker` 130 saniye beklemeden kapanır). "En az şu kadar bekler" sınırı kalır, yavaş bilgisayar onu bozmaz.
- **Saat atlaması:** Sanal makinenin saati saniyelerce atlayabilir (Docker Desktop'ta 3 saniyeye kadar ölçüldü). `make test-e2e`, gönderim sürerken veritabanındaki sıra zamanlarını kaydırarak bunu üretir ve kimsenin mesajsız kalmadığını veya iki mesaj almadığını sınar. Makinenin saatine dokunulmaz.
- **Uçtan uca** test (`make test-e2e`), `docker compose` ortamıyla HTTP ve SSE üzerinden konuşan Go testidir, tarayıcı kullanmaz.
- **Tek komut:** `make test` linter'ı, backend, arayüz ve uçtan uca testleri birlikte koşar; hedef en çok 5 dakikadır. Ayırmak zaman kazandırmıyordu ([ADR 0035](docs/adr/0035-test-yaklasimi.md)). Parçalar tek başına da çalışır: `make lint`, `make test-go`, `make test-web`, `make test-e2e`. Her uçtan uca grubun da kendi komutu vardır: `make test-e2e-outage`, `-clock`, `-dashboard`, `-rest`.
- **Ortak kontrol:** Gönderim yapan her testin sonunda sayaçlar, açık kanalın işi, kişi başına mesaj sayısı ve izinler denetlenir.
- **Kanıt:** Beş kritik koruma bir kez bilerek bozulur ve testin düştüğü görülür. Kabul kriteri, onu kanıtlayan testin adıyla işaretlenir.

**Neden:** Windows'ta yarış denetimi ve SIGTERM çalışmaz. Taklit bir kayıt katmanı kilitleri göstermez. Ayrı kopya 30-115 ms sürer (ölçüldü).

**Bilinen sınır:** Test container'ı Docker soketine erişir. Çökme testleri River'ın sabit lider süresi yüzünden 16-18 saniye sürer. Tarayıcının bağlantı sınırı elle denenir.

**Elenen seçenekler:** [ADR 0035](docs/adr/0035-test-yaklasimi.md)

### D54. Yazılan her tablonun `domain`'de bir modeli vardır, geçiş kuralı yalnızca Go kodundadır
**Karar:** Uygulamanın satır eklediği veya değiştirdiği 12 tablonun her biri bir `domain` modeline karşılık gelir ([liste](docs/design/backend.md)). Bir test, modeli olmayan tabloyu reddeder.

- **SQL'de kalan kurallar:** Go'ya taşınması ek sorgu isteyen veya limiti tek cümleyle koruyan kurallar (tekrar önceliği, gönderim aralığı, adresin kapanması, AI bütçesi). Sayıları `domain`'den alırlar.

- **Kopya yoktur:** Başlatılmış kampanya değişmediği için kuralı ve metni ikinci bir tabloya kopyalanmaz.
- **Durum olayı yoktur:** Kampanyanın durumu, onu değiştiren transaction'da yazılır.
- **Geçişler:** Hangi durumdan hangisine geçileceğine `domain` karar verir. SQL yalnızca satırın hâlâ okunan durumda olduğunu kontrol eder.
- **Çelişkili durum kurulamaz:** Kampanya, üretim ve kanalda durum yalnızca metotlarla değişir. Atlanma ve başarısızlık nedenleri ayrı tiplerdir.
- **Toplu değişiklik:** Sonuç kişiye göre değişiyorsa satırlar gruplarla okunur ve `domain` karar verir. Herkeste aynıysa yalnızca SQL çalışır.
- **Döngüde sorgu yoktur:** Kişi veya kampanya sayısı kadar sorgu atılmaz; hepsi tek turda okunur ve yazılır. Bir test, sonuç işleme ve temizlik akışlarında 1 ve 5 kampanyanın aynı sayıda tur istediğini denetler. Kendi transaction'ı veya provider çağrısı olan işler (5.000'erlik adımlar, tek tek sorulan batch'ler) ve en fazla iki kanal üzerinde dönen adımlar bunun dışındadır.
- **Kurala uymayan metin** saklanır ve gösterilir, ama kampanya başlatılamaz. Sorunlar saklanmaz, her okumada hesaplanır. İstenenden farklı indirim yalnızca uyarıdır.
- **Başarısız kampanya** hangi aşamada kaldığını saklar. Alıcı hazırlama kendiliğinden 5 kez denenir; sonra kampanya kesin olarak `failed` olur ve **Tekrar dene** çalışmaz.

**Neden:** Modeli olmayan tablonun kuralı SQL'de gizli kalıyordu. Kural tek yerde olunca kod ile SQL ayrışamaz. Durum olayla değişseydi mesajlar giderken ekranda "Alıcılar hazırlanıyor" yazabilirdi. Aşama bilinmeseydi, eski bir başarısız üretimi yeniden denemek başlatılmış kampanyayı canlandırıp AI'a para harcatabilirdi.

**Elenen seçenekler:** [ADR 0027](docs/adr/0027-domain-modeli.md)

### D56. Veritabanı çelişkili kaydı kabul etmez, SQL elle yazılır
**Karar:** Postgres 18. Uygulama tabloları `public`, River tabloları `river` şemasındadır.

- **Gönderim ID'si** veritabanının ürettiği UUIDv7'dir. Provider'a giden etiket budur.
- **Durumlar** düz metindir; `CHECK` yalnızca bilinen değerleri ve birlikte dolması gereken kolonları kabul eder.
- **Foreign key'ler** kullanılır. İki istisna: webhook olayı bilinmeyen gönderimi de kaydedebilir; kampanyanın üretimi commit anında denetlenir, çünkü iki satır birbirini gösterir.
- **İzinler** ayrı tablodadır: müşteri ve kanal başına yalnızca anlık değer. İzin değiştirici, araya STOP veya şikâyet girdiyse eski izni geri açmaz.
- **Tekrar:** Bekleyen kişinin deneme zamanı doluysa tekrar, boşsa ilk gönderimdir. Provider'da bulunamayan belirsiz kişi tekrar sayılır.
- **AI'ın ham yanıtı** düz metin olarak saklanır.
- **Sorgular** pgx ile elle yazılır, sqlc kullanılmaz.

**Neden:** Koddaki bir hata yanlış kaydı sessizce yazmak yerine hata almalıdır. Artan sayı ID'si olsaydı, veritabanı sıfırlanınca eski bir mesajın geç gelen sonucu başka bir kişiye yazılabilirdi. Yarıda kesilen AI yanıtı geçerli JSON değildir; JSONB olsaydı kaydedilemezdi. En kritik üç sorgu kural SQL'ini içerdiği için sqlc'ye giremez.

**Elenen seçenekler:** [ADR 0029](docs/adr/0029-postgres-semasi.md)

### D57. Go'nun kendi araçları öncelikli, kurulum elle yapılır
**Karar:** Standart kütüphanenin yettiği yerde paket eklenmez.

- **Config:** koanf; koddaki varsayılanlar, sonra ortam değişkenleri. `.env` dosyasını Compose okur. Boş değer verilmemiş sayılır. Bizim ayarlarımız `SCC_` ile başlar, bilinmeyen `SCC_*` adı veya hatalı değer açılışı durdurur; bütün hatalar birlikte yazılır.
- **Ne ayar olur:** Ortama göre değişenler ve spec'in ayar dediği değerler. Batch boyutu, tur aralığı, iş zaman aşımı ve kurtarma süresi kodda sabittir.
- **AI anahtarı** yalnızca `worker`'a verilir. `api` modu `SCC_LIVE_MODE` ile öğrenir. Anahtarlar, yazdırılınca `[redacted]` çıkan `Secret` tipindedir.
- **Kurulum:** `infrastructure/bootstrap` paketi telemetry, Postgres, migration, seed ve Valkey'i açar; `api` ve `worker` paylaşır. Geri kalanını her `main` kendisi bağlar.
- **Yaşam döngüsü:** İlk hata bütün süreci durdurur, kaynaklar ters sırayla kapanır. Sahibi olmayan goroutine başlatılmaz.
- **JSON:** Her yerde `encoding/json/v2`. AI çıktısında ve ekrandan gelen istekte bilinmeyen alan reddedilir; webhook ve provider yanıtında yok sayılır.
- **ID:** Standart `uuid` paketi ve tek generic tip, `ID[T]`.
- **Valkey** kapalıyken de client kurulur ve sonra kendisi bağlanır. Kütüphanenin retry'ı kapalıdır.
- **Provider istemcisi:** `net/http`. `Idempotency-Key` başlığı yollanmaz ve yönlendirme izlenmez; ikisi de POST'u kendiliğinden tekrarlatabilir.
- **Test ve linter:** `testing`, `testing/synctest`, `go-cmp`, `testcontainers-go`. `golangci-lint` `make lint` komutundadır, `make test` onu da koşar.

**Neden:** Sessizce 0 olan bir limit veya gizli bir HTTP tekrarı, yanlış veya çift gönderime yol açar. İnternete açık süreçte AI anahtarı bulunmamalıdır. Provider'ın gövdeye alan eklemesi sonuçları kaybettirmemelidir.

**Elenen seçenekler:** [ADR 0030](docs/adr/0030-kutuphaneler-ve-kurulum.md)

### D58. Beklenen hata tiplidir, bir kez loglanır ve kişisel veri taşımaz
**Karar:**

- **Tip:** Beklenen hata `domain`'de tür ve kod taşır. HTTP koduna yalnızca `httpapi`'deki tek işleyici çevirir. Tanınmayan hata 500 olur, metni dışarı gitmez.
- **Yazma satır değiştirmezse** kampanya bir kez okunur ve aynı `domain` kontrolü nedeni bulur. Yazma tekrarlanmaz.
- **Provider ve AI yanıtını** `infrastructure` sınıflandırır, ne yapılacağına `domain` ve use case karar verir. Tanınmayan sonuç "gitmedi" değil, belirsiz sayılır.
- **River'a hata** yalnızca iş yarım kaldıysa döner. 429 veya AI reddi gibi sonuçlar kaydedilir ve iş başarılı biter.
- **Log:** Hatayı yalnızca son bulduğu yer loglar.
- **Kişisel veri:** JSON hatasının metni ve provider'ın hata gövdesi hiçbir hataya, loga veya span'e girmez; yalnızca kod ve konum yazılır.
- **Panic:** İstek ve River işi panic'i yakalanır. Süreç boyu çalışan parçada yakalanmaz, süreç yeniden başlar.

**Neden:** JSON kütüphanesinin hata metni girdiyi aynen içerir (ölçüldü) ve River bu metni saklar. Aynı hatanın her katmanda loglanması gerçek nedeni gizler. Yazmayı kendiliğinden tekrarlamak, pazarlamacının görmediği bir değişikliği ezebilir.

**Elenen seçenekler:** [ADR 0031](docs/adr/0031-hata-yonetimi.md)

### D61. Bir kampanyaya ne olduğu, kampanya kimliğiyle tek ekrandan görülür
**Karar:** `campaign_id` ortak kimliktir. Kampanyayla ilgili her span ve log onu taşır; Grafana'daki kampanya sayfası hepsini bu kimlikle birleştirir.

- **İzler:** HTTP isteği ve açtığı iş aynı izdedir. Her batch'in kendi izi vardır ve iz kimliği `batch_id`'dir. Webhook ve kontrol işi kendi izindedir, batch'e link verir.
- **Span'ler anlamlı adımlarda açılır:** kampanya oluşturma, her AI denemesi, kural doğrulama, kitle sayımı, alıcı hazırlama, batch, provider çağrısı, sonuç işleme, iptal. Başarısız AI denemesi ayrı ve hatalı görünür.
- **Kampanya sayfası** olayları sırasıyla, AI denemelerini, batch'leri sonuçlarıyla ve hataları gösterir.
- **Sistem sayfası** kanalın şu an ne kadar daha duracağını, üst üste kaç hata aldığını ve her duraklamanın nedenini, süresini ve sapmasını gösterir.
- **Gürültü:** İzi yalnızca HTTP isteği, gerçek iş ve batch başlatır. Boş periyodik iş ve saniyelik okuma iz açmaz. Örnekleme yapılmaz.
- **Metrikler:** Tek ölçüm OTLP'ye ve `/metrics`'e gider, Grafana yalnızca OTLP'yi okur. Veritabanından okunan sayıları yalnızca `api` verir. Etiketlerde kimlik bulunmaz.
- **Kişisel veri:** Benzersiz değerli bir müşteriyle bütün akış çalıştırılır; telefonu, email'i, ismi veya istek metni herhangi bir çıktıda bulunursa test düşer.

**Neden:** 8.000 kişilik kampanya 80 batch ve saatler sonra gelen webhook demektir; hepsi tek izde okunamaz. Kampanya kimliği ilk istekten beri bellidir, ikinci bir kimlik gerekmez.

**Bilinen sınır:** Süreç, commit ile sayaç artışı arasında ölürse metrik biraz eksik kalır. Kesin sayı `campaign_stats` tablosundadır. İzler ve loglar container ile birlikte silinir.

**Elenen seçenekler:** [ADR 0034](docs/adr/0034-gozlemlenebilirlik.md)

### D32. Migration ve seed Go kodundan, servis açılırken çalışır
**Karar:** Migration dosyaları binary'nin içindedir. `api` ve `worker` açılırken migration'ı çalıştırır; Postgres kilidi aynı anda yalnızca birinin çalıştırmasını sağlar. Sıra aynı kilit altında şudur: uygulama migration'ları, River migration'ı, müşteri tablosu boşsa seed. Seed tek transaction'dır. Geri alma migration'ı yazılmaz. Servis bunlar bitmeden hazır sayılmaz.

**Neden:** Elle yapılacak bir adım kalmaz. Seed parça parça yazılsaydı yarıda kesilince sonraki açılış tabloyu dolu görür ve eksik müşteriyle devam ederdi.

**Elenen seçenekler:** [ADR 0013](docs/adr/0013-ek-container-eklenmez.md)

### D33. Gözlemlenebilirlik tek container'dır: `grafana/otel-lgtm`
**Karar:** İzler, metrikler ve loglar OTLP ile bu container'a gider. Dashboard repodaki dosyadan yüklenir. İzler kişi başına değil batch başına tutulur (D61). Uygulama ayrıca `/metrics` sunar: gönderim sonucu, retry, 429, belirsiz sonuç, sonuç bekleyen gönderim, bekleyen iş, AI token'ı ve maliyeti.

**Neden:** Tek container, hızlı açılış ve hazır dashboard şartlarının üçünü de dokümanı doğrulanan tek seçenektir. Grafana açılışın 5 saniyenin altında olduğunu belirtir.

**Bilinen sınır:** Üreticisi bu imajı geliştirme, demo ve test için önerir. Üretimde uygulama değişmeden başka bir OTLP hedefine yönlendirilir.

**Elenen seçenekler:** [ADR 0013](docs/adr/0013-ek-container-eklenmez.md)

### D34. Health check'ler
**Karar:** `/livez` yalnızca sürecin ayakta olduğunu söyler. `/readyz` Postgres'i şart koşar. Valkey ve Claude kontrol edilmez.

**Neden:** `/livez` veritabanına baksaydı bir DB kesintisi bütün servisleri yeniden başlatırdı. Claude veya Valkey kesintisi, süren kampanyaların gönderimini ve izlenmesini engellememelidir.

**Nereden bakılır:** Üçü de Docker ağının içindeki `9090` portundadır, web adresinden açılmaz. Komutlar [README](README.md)'dedir.

## Senaryo modu

### D63. Senaryo modu gerçek sistemi bozar ve sözlerini kanıtla denetler
**Karar:** Test eden kişi ekranda arıza seçer. Koşu kendi kampanyasını gerçek sistemde gönderir, arızaları gerçekten üretir ve sonunda her sözün yanına sonucunu ve kanıtını yazar. Mod `docker compose up` ile açık gelir. Aynı anda tek koşu olur.

- **Dört sonuç:** ✗ (bozuldu), "denenmedi", "bilinen sınır", ✓ (tutuldu). Koşunun sonucu bu sırada en kötüsüdür. Arıza etki etmediyse veya kanıt eksikse ✓ yazılmaz; kanıtlanmış ihlal her zaman ✗ olur.
- **Ortak sözler:** Kimse kaybolmaz. Kimseye aynı kanaldan iki mesaj gitmez. Ekrandaki sayı provider'ın kaydıyla aynıdır. İzni son kontrolde kapalı olana mesaj gitmez. Kanaldan saniyede en fazla 100 mesaj gider. Kampanya kendiliğinden tamamlanır.
- **Her arızanın kendi sözü** vardır; süreli olanlar: `worker` ölümünden sonra en geç 2,5 dakika, Postgres dönünce en geç 2,5 dakika, provider kesintisi bitince en geç 100 saniye. Valkey veya `api` tek başına ölünce gönderim hiç durmaz. Tam liste [spec §14](docs/spec.md)'tedir.
- **"Hepsini çalıştır"** her arızayı en az bir kez deneyen 25 koşudur (yaklaşık 48 dakika). Case metninin adıyla istediği altı durumun her biri ayrı koşudur, yedincisi hepsini birden dener.

**Neden:** Dayanıklılık yalnızca testte veya belgede kalırsa onu deneyen kişi göremez. Yeşil işaret ancak arızanın etki ettiği de kanıtlanırsa anlam taşır.

**Bilinen sınır:** Provider isteği çok geç işlerse aynı mesaj bir kişiye aynı kanaldan en fazla 3 kez gider (D22). Arızalar o sırada gönderilen diğer kampanyaları da etkiler; ekran bunu yazar.

**Elenen seçenekler:** [ADR 0036](docs/adr/0036-senaryo-modu.md)

### D64. Koşuyu `runner` yönetir, container'ları yalnızca `gate` öldürür
**Karar:** İki ayrı servistir. `runner` tarayıcıdan isteği alır, koşuyu yürütür ve denetler; Docker'a erişemez. `gate` Docker soketini gören tek parçadır, yalnızca `runner`'dan ve aralarındaki özel ağdan istek alır.

- **`gate`'in bildiği işler sabittir:** `worker`, `api`, Valkey veya Postgres'i listedeki bir süre kadar öldürmek, geri açmak, durumunu söylemek. Container'ı Compose etiketinden bulur, dışarıdan kimlik veya serbest metin almaz.
- **Geri açma `gate`'in işidir:** Süreyi o sayar ve her açılışında kapalı bulduğu servisi açar. `runner` ölse de süre işler.
- **`runner` ölürse** Docker onu yeniden açar, o da koşunun kaydından devam eder.
- **Erişim:** nginx `/api/scenario/` yolunu doğrudan `runner`'a verir. `Origin` sayfanın adresi, `Host` ise `localhost`, `127.0.0.1` veya testin kullandığı `web` olmalıdır.
- **Başlama şartı:** Hazırlanan, gönderilen veya AI'ı çalışan başka kampanya yoktur.
- **Uygulama tablolarına** `runner` yalnızca iki şey yazar: izin kapatma arızası ve kendi kampanyasının ilk soru saati (`next_check_at`). Kendi `campaign_channels` satırını en fazla 5 saniye kilitleyebilir.
- **Soket yoksa** uygulama ve provider arızaları çalışır, süreç ölümleri seçilemez. Soketin yolu `SCC_DOCKER_SOCKET` ayarıdır.

**Neden:** Docker soketi bilgisayarda tam yetkidir. Tarayıcıdan istek alan kod ona erişmemelidir.

**Bilinen sınır:** Elle durdurulmuş `worker` da `gate` yeniden açılınca açılır.

**Elenen seçenekler:** [ADR 0036](docs/adr/0036-senaryo-modu.md)

### D65. Arıza gerçekten üretilir, uygulama koduna "ölmüş gibi yap" dalı girmez
**Karar:**
- **Süreç ölümü:** O işi yapan `worker` seçilen anda dışarıdan bekletilir (provider yanıtı veya satır kilidiyle) ve öldürülür. İşin sahibi ve satırların izi birlikte tutmazsa arıza "denenmedi" olur, kendiliğinden tekrarlanmaz.
- **Provider arızaları:** `runner` hepsini kimlikli ve süreli tek planda yollar. Süreyi provider sayar, plan bitince rastgele akışa kendisi döner. Aynı plan ikinci kez etki etmez.
- **AI arızaları:** Sahte AI `runner`'ın içindedir ve gerçek istemciyle çağrılır. `worker` yalnızca koşunun sabit istek metnini ona yönlendirir. **Hiçbir koşu canlı modda da para harcamaz**, gerçek anahtar sahte AI'a gitmez.
- **Kısalan tek bekleme** provider'a ilk sorudur (SMS'te 5, email'de 15 dakika yerine 20 saniye), yalnızca koşunun kampanyasında. Ekran gerçek süreyi de yazar.

**Neden:** Taklit edilen arıza, gerçek arızada ne olacağını kanıtlamaz.

**Elenen seçenekler:** [ADR 0036](docs/adr/0036-senaryo-modu.md)

### D66. Tanık provider'ın kaydıdır, denetim de denetlenir
**Karar:** Koşu, her şey susunca veya son arızadan 8 dakika sonra biter. Provider'ın kaydı `deliveries` ile kişi kişi, sayaçlar satırlarla, ekranın sayıları sayaçlarla karşılaştırılır. Gereksiz her ikinci kabul, teslim edilmese de ✗ olur.

- **Hüküm** kanıtı alıp sonuç dönen saf bir fonksiyondur. Her sözün, sağlam kanıtı tek yerinden bozan bir testi vardır; bozma örneği olmayan söz `make test`'i düşürür.
- **İzin:** Mesajın `batch_id` değerindeki saatten önce kapanmış izne mesaj gittiyse ✗ olur. Sonra kapandıysa hüküm verilmez, sayısı yazılır. Bu saatten önceki son 1 saniye de "sonra" sayılır: değişikliğin damgası commit'ten öncedir, kontrol onu henüz göremez.

- **Kanıt okunur:** Hüküm sayıları kişi listelerinden toplanır, ayrıca tutulmaz. Ekran her sözün ne demek olduğunu, kaç kişinin hangi sonuca düştüğünü gösterir. Kişiler yalnızca sorun varsa, gönderim kimliği ve adımlarıyla listelenir (grup başına ilk 50). Aynı liste loga da yazılır.

**Neden:** Yalnızca toplamlara bakmak, birine iki mesaj gidip öbürüne hiç gitmemesini göstermez. Hiç ✗ vermeyen denetim de yeşil görünür.

**Bilinen sınır:** 8 dakika hesaptır, ilk koşularda ölçülür.

**Elenen seçenekler:** [ADR 0036](docs/adr/0036-senaryo-modu.md)

### D67. Koşu kendi dosyasında durur, ekranı zaman çizgisidir
**Karar:** Her koşu, `runner`'ın volume'unda satır satır eklenen tek dosyadır; son 100 koşu saklanır. Her adım yapılmadan önce "yapılacak", sonra "yapıldı" yazılır. Dosyada telefon, email ve isim yoktur.

- **Ekran:** Servisler satır, arızalar bloktur; sözler ve olaylar altındadır. Kurulum, koşu ve sonuç aynı çizimdir. Bütün verisini `runner`'dan, D52'nin akış biçimiyle alır; `api` ölüyken de canlı kalır. Üst menüdeki "Senaryo modu" bağlantısından açılır.
- **Grafana:** Arızalar iki mevcut sayfaya aralık olarak işaretlenir, `scc_service_up` servislerin durumunu verir. Yeni dashboard yoktur. Grafana kapalıysa işaret atlanır.

**Neden:** Postgres ve Valkey koşuda ölebilir. Arızaların çakıştığı an yalnızca zaman çizgisinde doğrudan görünür.

**Bilinen sınır:** Öldürülen sürecin yaklaşık son 1 saniyelik izi ve logu, son 5 saniyelik metriği kaybolur. Sözler bunlara dayanmaz.

**Elenen seçenekler:** [ADR 0036](docs/adr/0036-senaryo-modu.md)

## Kapsam dışı

- Kullanıcı hesabı, rol ve çoklu şirket desteği
- Gerçek kişilere veya gerçek provider'lara gönderim
- Farklı kampanyalar arasında aynı metnin tekrarını engellemek. Tekillik kampanya içindedir; aynı kampanya iki kez oluşturulup başlatılırsa mesaj iki kez gider
- Başlatılmış kampanyanın metnini değiştirmek
- Müşteri ekranı ve kapalı adresi tek tek elle açma
- İleri tarihli gönderim, başarısızları elle yeniden deneme, İngilizce arayüz ve CI
