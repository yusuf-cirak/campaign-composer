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
Bir segment kuralına uyan ve kanala izin vermiş müşteriler.
_Kullanma_: liste, segment

**İzin** (`consent`):
Müşterinin bir kanaldan mesaj almayı kabul etmesi. Her kanal için ayrıdır.

**Desteklenmeyen koşul** (`unsupported condition`):
İstekte geçen ama katalogla ifade edilemeyen koşul.

## Kampanya

**Pazarlamacı** (`marketer`):
Kampanyayı hazırlayan ve başlatan kişi.
_Kullanma_: kullanıcı, müşteri

**İstek** (`prompt`):
Pazarlamacının kampanyayı anlattığı serbest metin.

**Talimat** (`instruction`):
Pazarlamacının var olan kitleyi veya metni değiştirmek için yazdığı metin.

**Brief** (`brief`):
İstekten çıkarılan teklif, indirim yüzdesi, ton ve amaç.

**Kanal** (`channel`):
Mesajın gittiği yol: SMS veya email.

**Template** (`template`):
Bir kampanyanın bir kanal için onaylanan metni.

**Ret metni** (`opt-out text`):
Her mesaja sistemin eklediği, mesaj almayı bırakma bilgisi.

**Başlatma** (`launch`):
Pazarlamacının kampanyayı onaylayıp gönderime vermesi. Geri alınamaz.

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
Provider'a tek istekte giden, aynı kanala ait en fazla 100 gönderim.

**Gönderim zinciri** (`send chain`):
Bir kanalda art arda çalışan ve her biri bir batch gönderen işler. Her kanalda tek zincir vardır.

**Sıra** (`slot`):
Bir kanalda bir batch'in gönderilebileceği an.

**Belirsiz sonuç** (`unknown outcome`):
Provider'ın mesajı alıp almadığının bilinmediği durum.

**Atlanan** (`skipped`):
İzni kalktığı veya kurala artık uymadığı için gönderilmeyen gönderim. Hata değildir.
