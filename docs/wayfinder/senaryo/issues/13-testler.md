# Otomatik testler

Type: grilling
Status: open
Blocked by: 04, 05, 08, 09

## Question

Aynı senaryo tanımı ekrandan ve `make test-e2e` ile nasıl çalışır?

- Hangi senaryolar `make test-e2e` içinde koşar? Süresi bugün yaklaşık 5 dakika; üst sınır ne olur?
- `TestCrash_ChannelsGoOnWithinTwoMinutes` ortak tanıma mı geçer? `make test` içindeki çökme testleri aynen kalır mı?
- Koşuyu yöneten parçanın kendi testleri: yarıda ölmesi, izin verilmeyen ad ve süre, başka siteden gelen istek.
- Denetimin hatayı yakaladığını gösteren test: bilerek bozulan sistemde ✗ çıkmalıdır.
- Playwright kullanılmaz; ekran testleri jsdom'da kalır.

"Provider arızalarının birleştirilmesi" kararından gelenler:

- Kanıtlanacaklar: süresi dolan arıza ve plan kendiliğinden biter; aynı plan ikinci kez etki etmez; bekletilen istek bağlantı kopunca kaydedilmez; gerçek container ölümünde bağlantının koptuğu görülür.

"Sözlerin denetlenmesi ve kanıt" kararından gelenler:

- Her sözün bir bozma testi vardır: sağlam kanıt tek yerinden bozulur, yalnızca o söz ✗ olur. Bozma testi olmayan sözün eklenmesini ne engeller?
- Son izin kontrolü ve provider'a sorma adımı birer kez elle kaldırılıp gerçek koşunun ✗ verdiği görülür. Bu kalıcı test değildir; yukarıdaki "bilerek bozulan sistem" sorusunu yanıtlar.
