# 30: Üstel bekleme, rastgele sapma ve devre kesici

Status: done

**Kaynak:** D21, D22; [ADR 0010](../adr/0010-retry-ve-belirsiz-sonuc.md)

## Ne yapılacak

Tekrar beklemeleri tek yerde hesaplanır: ikiye katlanır ve rastgele sapma alır. Provider üst üste belirsiz yanıt verirse kanal istek atmayı bırakır.

## Önce bitmesi gerekenler

- [29](29-use-case-adlari.md)

## Dikkat

- Sapma beklemeyi hiç kısaltmaz; `Retry-After` dolmadan istek gitmez.
- Çöken worker'ın yarım işi devre kesiciyi açmaz.

## Kabul kriterleri

- [x] Telefonu kapalı kişi 5, 10 ve 20 saniye sonra denenir; birlikte hata alanlar birlikte denenir
  - `TestErrors_UnreachablePhoneIsTriedThreeTimesMore`
- [x] 429'da `Retry-After` uygulanır; yoksa bekleme 5 saniyeden 60 saniyeye uzar
  - `TestCloseTurn_LimitWithoutATimeGrows`, `TestErrors_RetryAfterStopsEveryCampaignOfTheChannel`
- [x] Sapma beklemeyi kısaltmaz, sınırını aşmaz
  - `TestWithJitter_NeverShortensAWait`, `TestBackoff_DoublesUpToTheLongest`
- [x] Üçüncü belirsiz yanıt kanalı 10 saniye durdurur, sonra tek istek gider; düzelince gönderim sürer
  - `TestSendChain_StopsAfterTheThirdLostAnswer`, `TestErrors_SeriesOfLostAnswersStopsTheChannel`
- [x] `retry` paketi yalnızca standart kütüphaneyi kullanır
  - `TestArchitecture_ImportsFollowTheLayers`
- [x] `make test`, `make test-e2e` ve `make lint` geçer
