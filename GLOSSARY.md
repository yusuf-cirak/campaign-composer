# Smart Campaign Composer

Pazarlamacının doğal dildeki isteğini kitleye, mesaja ve gönderime dönüştüren uygulamanın dili. Parantez içi, koddaki karşılığıdır.

## Kitle

**Müşteri** (`customer`):
Mesaj alabilecek sahte kişi.
_Kullanma_: kullanıcı, abone

**Davranış** (`behavior`):
Müşterinin tarihli bir eylemi. Örneğin sepete ekleme veya satın alma.
_Kullanma_: event, aktivite

**Davranış türü** (`behavior type`):
Katalogdaki bir davranış çeşidi ve onun taşıdığı özellikler.

**Katalog** (`catalog`):
Kuralda kullanılabilen alanların, davranışların ve operatörlerin tam listesi.

**Segment kuralı** (`rule`):
Hangi müşterilerin seçileceğini katalog terimleriyle anlatan koşullar.
_Kullanma_: filtre, sorgu

**Kitle** (`audience`):
Bir segment kuralına uyan, kanala izin vermiş ve o kanalda adresi açık müşteriler.
_Kullanma_: liste, segment

**Farklı kişi** (`unique recipient`):
Seçili kanalların en az birinden mesaj alacak müşteri. İki kanaldan da mesaj alacak kişi bir kez sayılır.
_Kullanma_: toplam kişi

**İzin** (`consent`):
Müşterinin bir kanaldan mesaj almayı kabul etmesi. Her kanal için ayrıdır.

**Kapalı adres** (`address block`):
Kalıcı hata verdiği için bir kanalda artık mesaj yollanmayan telefon veya email. İzinden farklıdır: kişi reddetmemiştir, adres çalışmıyordur.

**Desteklenmeyen koşul** (`unsupported condition`):
İstekte geçen ama katalogla ifade edilemeyen koşul.

## Kampanya

**Pazarlamacı** (`marketer`):
Kampanyayı hazırlayan ve başlatan kişi.
_Kullanma_: kullanıcı, müşteri

**İstek** (`prompt`):
Pazarlamacının kampanyayı anlattığı serbest metin.

**Örnek** (`example`):
Sistemle gelen hazır istek veya talimat. Test modunda yalnızca örnekler çalışır.

**Talimat** (`instruction`):
Pazarlamacının var olan kitleyi veya metni değiştirmek için yazdığı metin.

**Brief** (`brief`):
İstekten çıkarılan teklif, indirim yüzdesi, ton ve amaç.

**Kanal** (`channel`):
Mesajın gittiği yol: SMS veya email.

**Kampanya kanalı** (`campaign channel`):
Başlatılmış bir kampanyanın tek kanaldaki gönderimi. İptal edilen budur.
_Kullanma_: iş

**Template** (`template`):
Bir kampanyanın bir kanal için onaylanan metni.

**Ret metni** (`opt-out text`):
Her mesaja sistemin eklediği, mesaj almayı bırakma bilgisi.

**Başlatma** (`launch`):
Pazarlamacının kampanyayı onaylayıp gönderime vermesi. Geri alınamaz, ama süren gönderimin kalanı iptal edilebilir.

**Üretim** (`generation`):
Bir niyet için AI'ın kural veya metin yazması. Bir kampanyada aynı anda tek üretim çalışır.

**AI bütçesi** (`ai budget`):
Bir günde AI çağrılarına ayrılabilecek en yüksek tutar ve o gün ayrılan ve harcanan para.

**Taslak akışı** (`draft stream`):
AI yazarken ekrana gelen, henüz doğrulanmamış metin parçaları. Kaybolması sonucu etkilemez.

**Niyet** (`intent`):
Pazarlamacının tek bir isteği. Bağlantı kopunca yapılan tekrar aynı niyettir; aynı talimatı bilerek yeniden istemek yeni niyettir.

## Gönderim

**Gönderim** (`delivery`):
Bir kampanyanın bir müşteriye bir kanaldan giden tek mesajı.
_Kullanma_: iş, kayıt

**Hazırlama** (`expansion`):
Kitledeki her müşteri için gönderim oluşturulması.

**Batch** (`batch`):
Provider'a tek istekte giden, aynı kampanyanın aynı kanalına ait en fazla 100 gönderim.

**Gönderim zinciri** (`send chain`):
Bir kanalda art arda çalışan ve her biri bir batch gönderen işler. Her kanalda tek zincir vardır.

**Kanal beklemesi** (`pause`):
Provider hatası nedeniyle bir kanalda bütün kampanyaların gönderiminin geçici olarak durması. Süresi dolunca kendiliğinden biter.
_Kullanma_: iptal, durdurma

**Tur** (`turn`):
Gönderim zincirinin bir kampanya seçip bir batch göndermesi.

**Sıra** (`slot`):
Bir kanalda bir batch'in gönderilebileceği an.

**Belirsiz sonuç** (`unknown outcome`):
Provider'ın mesajı alıp almadığının bilinmediği durum.

**Kabul** (`provider sent`):
Provider'ın mesajı göndermek üzere alması. Mesajın alıcıya ulaştığı anlamına gelmez.
_Kullanma_: gönderildi

**Sonuç bekleyen** (`awaiting result`):
Yola çıkmış olabilecek ama sonucu henüz bilinmeyen gönderim: yoldaki, belirsiz veya kabul edilmiş. İptal bunları geri alamaz.

**Teslim** (`delivered`):
Provider'ın, mesajın alıcıya ulaştığını bildirmesi.

**Doğrulanamayan** (`unconfirmed`):
Gitmiş olabilecek ama sonucu süresi içinde öğrenilemeyen gönderim.

**Webhook olayı** (`webhook event`):
Provider'ın bir gönderimin sonucunu sonradan bildirmesi.

**Kontrol işi** (`reconciliation`):
Sonucu gelmeyen gönderimleri provider'a soran düzenli iş.

**Tekrar** (`retry`):
Kişiye ait geçici hatadan sonra aynı gönderimin yeniden denenmesi.

**İptal** (`cancel`):
Bir kampanyanın bir kanaldaki gönderiminin, kalan kişilere yollanmadan kesin olarak kapatılması. Pazarlamacı veya sistem yapar, geri alınamaz.
_Kullanma_: durdurma, duraklatma, bitirme

**Atlanan** (`skipped`):
İzin, kural, kapalı adres veya iptal nedeniyle gönderilmeyen gönderim. Hata değildir.

## Senaryo modu

**Arıza** (`fault`):
Koşu sırasında bilerek yaratılan tek bir bozukluk. Kendi başlangıcı ve süresi vardır. Örneğin provider'ın 429 dönmesi veya worker'ın ölmesi.

**Senaryo** (`scenario`):
Birlikte denenen bir veya daha çok arıza ve sistemin onlara karşı verdiği sözler. Hazır gelir veya ekranda birleştirilir.

**Koşu** (`run`):
Bir senaryonun gerçek sistemde, kendi kampanyasıyla bir kez çalıştırılması. Aynı anda tek koşu olur.
_Kullanma_: oynatma, simülasyon

**Söz** (`promise`):
Sistemin arızaya rağmen tutması gereken, koşunun sonunda kanıtla denetlenen davranış.

**Bilinen sınır** (`known limit`):
Sistemin önceden yazılmış ve kabul edilmiş, sözün dışında kalan davranışı. Koşuda ✓ veya ✗ yerine kendi işaretiyle ve sayısıyla görünür.

**Denenmedi** (`not exercised`):
Arızanın etki etmediği veya kanıtın eksik kaldığı sözün sonucu. Ne tutulmuş ne bozulmuş sayılır.
_Kullanma_: geçti, atlandı

**Tanık** (`witness`):
Uygulamadan bağımsız olarak hangi mesajın kabul edildiğini ve ulaştığını bilen provider kaydı. Sözler ona karşı denetlenir.

**Koşu yöneticisi** (`runner`):
Koşuyu başlatan, yürüten, sözleri denetleyen ve bitiren parça. Hiçbir servisi kendisi öldüremez.

**Sahte AI** (`fake AI`):
Koşunun kampanyasına gerçek AI yerine yanıt veren ve istenen AI arızasını üreten parça. Para harcamaz. Test modundaki mock LLM'den ayrıdır.

**Docker kapısı** (`gate`):
Bir servisi seçilen süre kadar öldürüp geri açabilen tek parça. Yalnızca koşu yöneticisini dinler.
