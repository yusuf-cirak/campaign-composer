# Smart Campaign Composer

Pazarlamacının doğal dildeki isteğini kitleye, mesaja ve gönderime dönüştüren uygulamanın dili. Parantez içi, koddaki karşılığıdır.

## Kitle

**Müşteri** (`customer`):
Mesaj alabilecek sahte kişi.
_Kullanma_: kullanıcı, abone

**Davranış** (`behavior`):
Müşterinin tarihli bir eylemi. Örneğin sepete ekleme veya satın alma.
_Kullanma_: event, aktivite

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

**Kapalı adres** (`blocked address`):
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
Başlatılmış bir kampanyanın tek kanaldaki gönderimi. Durdurulan, sürdürülen ve bitirilen budur.
_Kullanma_: iş

**Template** (`template`):
Bir kampanyanın bir kanal için onaylanan metni.

**Ret metni** (`opt-out text`):
Her mesaja sistemin eklediği, mesaj almayı bırakma bilgisi.

**Başlatma** (`launch`):
Pazarlamacının kampanyayı onaylayıp gönderime vermesi. Geri alınamaz, ama süren gönderim durdurulabilir.

**Üretim** (`generation`):
Bir niyet için AI'ın kural veya metin yazması. Bir kampanyada aynı anda tek üretim çalışır.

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
Yola çıkmış olabilecek ama sonucu henüz bilinmeyen gönderim: yoldaki, belirsiz veya kabul edilmiş. Durdurma ve bitirme bunları geri alamaz.

**Teslim** (`delivered`):
Provider'ın, mesajın alıcıya ulaştığını bildirmesi.

**Doğrulanamayan** (`unconfirmed`):
Kabul edilen ama sonucu süresi içinde öğrenilemeyen gönderim.

**Webhook olayı** (`webhook event`):
Provider'ın bir gönderimin sonucunu sonradan bildirmesi.

**Kontrol işi** (`reconciliation`):
Sonucu gelmeyen gönderimleri provider'a soran düzenli iş.

**Tekrar** (`retry`):
Kişiye ait geçici hatadan sonra aynı gönderimin yeniden denenmesi.

**Durdurma** (`pause`):
Bir kampanyanın bir kanaldaki gönderiminin, pazarlamacı karar verene kadar bekletilmesi.
_Kullanma_: iptal

**Bitirme** (`finish`):
Durdurulan gönderimin kalan kişilere yollanmadan kapatılması.

**Atlanan** (`skipped`):
İzin, kural veya bitirme nedeniyle gönderilmeyen gönderim. Hata değildir.
