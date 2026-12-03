CREATE TABLE `kodesatuan` (
  `kode_sat` char(4) NOT NULL,
  `satuan` varchar(30) DEFAULT NULL,
  PRIMARY KEY (`kode_sat`) USING BTREE,
  KEY `satuan` (`satuan`) USING BTREE
)
;
