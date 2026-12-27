# Koşuyu yöneten parça ve yetkisi

Type: grilling
Status: resolved
Blocked by: 01

## Question

Arızayı başlatan ve bitiren parça nerede çalışır, hangi yetkiyi alır?

- **Yeri:** Ayrı bir servis mi? `web` ona `api`'dan geçmeden nasıl ulaşır? D32 ve D33'teki "ek servis yok" kararıyla ilişkisi yazılır.
- **Yetki:** Kullanıcı modun açık gelmesini ve komutun Docker içinde çalışmasını seçti. Bu yetki en aza nasıl iner? Kabul edilen işlemler, servis adları ve süreler sabit listedir.
- **Dışarıdan erişim:** Uygulamada giriş yok. Başka bir sitenin tarayıcı üzerinden koşu başlatması (CSRF, DNS rebinding) nasıl engellenir?
- **Kendisi ölürse:** Süresi dolan servisi kim geri açar? Yeniden açılınca yarım koşuyu nasıl toparlar? `docker compose down` koşu sırasında gelirse ne olur?
- **Başlama şartı:** Süren gönderim varsa koşu başlamaz. Bu nasıl anlaşılır, koşu sırasında pazarlamacının başlattığı kampanyaya ne olur?
- **Durdurma:** Koşu elle durdurulunca bütün servisler ve mock provider normale nasıl döner?

"Container'ı Docker içinden öldürüp geri açma" araştırmasından gelenler:

- Süzen parça hazır `wollomatic/socket-proxy` mi, etikete bakan küçük kendi proxy'miz mi olsun? Hazır olan container adına, dolayısıyla proje adına bağlıdır; `make test-e2e` farklı proje adı kullanır.
- Öldürülen container kendiliğinden kalkmaz, bu yüzden açılışta toparlama şarttır.
- Soket root'a aittir; imajdaki `app` kullanıcısı bağlanamaz.
- Soketi bağlayamayan kurulumda (rootless, ECI) uygulamanın kalanı yine açılmalıdır.

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

1. **İki ayrı servis**, ikisi de mevcut Go projesinden ve imajından çıkar:
   - **Koşu yöneticisi** (`runner`): ekrandan isteği alır, koşuyu yürütür, provider'a arızaları verir, kanıt toplar. Docker'a erişemez.
   - **Docker kapısı** (`gate`): Docker soketini gören tek parçadır ve root çalışır. Yalnızca yöneticiden, aralarındaki özel ağdan istek alır. Bildiği işler sabittir: `worker`, `api`, Valkey veya Postgres'i seçilen süre kadar öldürmek, geri açmak, durumlarını söylemek. Container'ı Compose etiketinden bulur; istemciden kimlik veya serbest metin almaz.
   - **Neden:** Soket bilgisayarda tam yetkidir. Tek servis olsaydı tarayıcıdan istek alan koddaki bir açık bütün bilgisayarı verirdi.
   - **Elenen:** `wollomatic/socket-proxy`; proje adına bağlıdır (`make test-e2e` başka ad kullanır) ve süre sayamaz. ADR 0013 ile çelişmez: orada ek servis, aynı iş onsuz yapılabildiği için elenmişti.
2. **Geri açma kapının işidir.** Süreyi kapı sayar, her açılışında kapalı bulduğu servisleri açar. Yönetici çökse de süre işler; kapı çökerse Docker onu yeniden başlatır. Bedeli: elle durdurulmuş worker da kapı yeniden başlayınca açılır.
   - `docker compose down` önce kapıyı kapatmalıdır; sıra `depends_on` ile kurulur. **Denenmedi**, testle doğrulanır.
3. **Yönetici ölürse koşu sürer.** Docker onu yeniden başlatır, yönetici koşunun kaydını okuyup kaldığı yerden devam eder. Yedek kopya ve lider seçimi yoktur. Kaçan sürenin kanıtı Postgres'ten ve provider'ın kaydından okunur; sonradan okunamayan kanıtın sözü "denenmedi" olur.
4. **Erişim:** nginx `/api/scenario/` yolunu `api`'ya uğramadan yöneticiye verir. Yeni port açılmaz. Yönetici `Origin`'in sayfanın adresi, `Host`'un `localhost`, `127.0.0.1` veya testin kullandığı `web` olmasını şart koşar. Yalnızca `Origin` ile `Host`'u karşılaştırmak DNS rebinding'e yetmez, çünkü o saldırıda ikisi aynıdır.
5. **Başlama şartı:** Hazırlanan, gönderimi süren veya AI'ı çalışan başka kampanya varken koşu başlamaz, ekran neyin beklendiğini yazar. Tamamlanmış ama sonuç bekleyen kampanya engel değildir.
6. **Koşu sırasında başka kampanya engellenmez.** Ekran, bu sırada başlatılan kampanyanın da arızalardan etkileneceğini yazar. Kanıt kampanya kimliğiyle ayrıldığı için karışmaz, süre sözleri uzayabilir.
7. **Durdurma** sırasıyla: provider rastgele akışa döner, kapalı servisler hemen açılır, koşunun kampanyası normal iptal isteğiyle iptal edilir, koşu "durduruldu" diye biter. Söz denetlenmez.
8. **Kampanyanın sahibi** koşuyu başlatan tarayıcının kimliğidir; kampanya normal API ile açılır, yoksa takip ekranında görünmez (D23). Yönetici kimliği kaydetmez ve loglamaz; yeniden başlayınca `campaigns.owner_id` alanından okur. Uygulama tablolarına yazmaz; izin kapatma arızası tek istisnadır. Ölüm anını yakalamak için kendi kampanyasının `campaign_channels` satırını en fazla 5 saniye kilitleyebilir.
9. **Soket yoksa** uygulama ve provider arızaları çalışır, süreç ölümleri seçilemez. Ekran nedenini ve düzelten komutu Windows ile Mac/Linux için ayrı, kopyalanabilir gösterir. Soketin yolu `SCC_DOCKER_SOCKET` ayarıdır; `/dev/null` süreç ölümlerini kapatır. Docker soketi bağlamayı tümden reddederse `docker compose up` hata verip ekranı hiç açmayabilir; o durumun komutu `README.md`'dedir.
