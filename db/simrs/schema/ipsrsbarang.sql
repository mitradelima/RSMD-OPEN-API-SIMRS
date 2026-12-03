CREATE TABLE `ipsrsbarang` (
  `kode_brng` varchar(15) NOT NULL,
  `nama_brng` varchar(80) NOT NULL,
  `kode_sat` char(4) NOT NULL,
  `jenis` char(5) DEFAULT NULL,
  `stok` double NOT NULL,
  `harga` double NOT NULL,
  `status` enum('0','1') NOT NULL,
  PRIMARY KEY (`kode_brng`) USING BTREE,
  KEY `kode_sat` (`kode_sat`) USING BTREE,
  KEY `nama_brng` (`nama_brng`) USING BTREE,
  KEY `jenis` (`jenis`(1)) USING BTREE,
  KEY `stok` (`stok`) USING BTREE,
  KEY `harga` (`harga`) USING BTREE,
  KEY `jenis_2` (`jenis`) USING BTREE,
  CONSTRAINT `ipsrsbarang_ibfk_1` FOREIGN KEY (`kode_sat`) REFERENCES `kodesatuan` (`kode_sat`) ON UPDATE CASCADE,
  CONSTRAINT `ipsrsbarang_ibfk_2` FOREIGN KEY (`jenis`) REFERENCES `ipsrsjenisbarang` (`kd_jenis`) ON UPDATE CASCADE
)
;
